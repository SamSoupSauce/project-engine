package rv32vm

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
)

// Trap causes defined by the RISC-V privileged ISA.
const (
	CauseInstructionAddressMisaligned = uint32(0)
	CauseInstructionAccessFault       = uint32(1)
	CauseIllegalInstruction           = uint32(2)
	CauseBreakpoint                   = uint32(3)
	CauseLoadAddressMisaligned        = uint32(4)
	CauseLoadAccessFault              = uint32(5)
	CauseStoreAddressMisaligned       = uint32(6)
	CauseStoreAccessFault             = uint32(7)
	CauseECALLFromMMode               = uint32(11)
	CauseMachineExternalInterrupt     = uint32(11)
)

// TrapError is a deterministic, structured core failure. The core also updates
// MEPC/MCAUSE and sets Halted before returning it.
type TrapError struct {
	PC          uint32
	Cause       uint32
	Address     uint32
	Value       uint32
	Instruction uint32
	Detail      string
}

func (e *TrapError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("rv32 trap at 0x%08x: cause=%d (%s)", e.PC, e.Cause, e.Detail)
	}
	return fmt.Sprintf("rv32 trap at 0x%08x: cause=%d", e.PC, e.Cause)
}

// ISAFlags records which extensions the core is allowed to execute. Only the
// base integer ISA is implemented in ticket 0039; M/A/C remain false.
type ISAFlags struct {
	ExtI bool
	ExtM bool
	ExtA bool
	ExtC bool
}

// TraceEntry is one retired instruction, suitable for a fixed-size harness ring.
type TraceEntry struct {
	PC       uint32
	RawWord  uint32
	RD       int
	NewValue uint32
}

// CoreRV32VM is the chip-agnostic RV32I execution core.
type CoreRV32VM struct {
	Regs       [32]uint32
	PC         uint32
	Halted     bool
	HaltOnTrap bool
	ClockHz    uint64
	ISAFlags   ISAFlags

	MStatus uint32
	MTVec   uint32
	MEPC    uint32
	MCause  uint32
	MIE     uint32
	MIP     uint32
	MCycle  uint64

	Bus        *MemoryBus
	Interrupts *InterruptMatrix
	Symbols    []ELFSymbol
	Trap       *TrapError
	RetireHook func(TraceEntry)

	isWaitingForInterrupt bool
	lastIRQMask           uint32
	cycleAccum            float64
}

func NewCoreRV32VM(bus *MemoryBus) *CoreRV32VM {
	if bus == nil {
		bus = NewMemoryBus()
	}
	return &CoreRV32VM{
		ClockHz:    1_000_000,
		HaltOnTrap: true,
		ISAFlags:   ISAFlags{ExtI: true},
		Bus:        bus,
		PC:         bus.FlashBase,
	}
}

func (c *CoreRV32VM) StepCycles(n uint64) error {
	for i := uint64(0); i < n; i++ {
		if c.Halted {
			return nil
		}
		c.EvaluateIRQs()
		if c.isWaitingForInterrupt {
			if c.pendingIRQ() {
				c.isWaitingForInterrupt = false
				if c.MStatus&(1<<3) != 0 {
					c.vectorInterrupt()
					continue
				}
			} else {
				// WFI consumes the remainder of the requested budget until a
				// mapped, enabled interrupt arrives.
				c.MCycle += n - i
				return nil
			}
		}
		if c.MIP&c.MIE != 0 && c.MStatus&(1<<3) != 0 {
			c.vectorInterrupt()
			continue
		}
		wfi, err := c.stepOne()
		if err != nil {
			return err
		}
		if wfi {
			c.isWaitingForInterrupt = true
			if c.pendingIRQ() {
				c.isWaitingForInterrupt = false
				if c.MStatus&(1<<3) != 0 {
					c.vectorInterrupt()
					continue
				}
			} else {
				remaining := n - i - 1
				c.MCycle += remaining
				return nil
			}
		}
	}
	return nil
}

func (c *CoreRV32VM) StepPhysicsTick(dtSeconds float64) error {
	if dtSeconds < 0 || math.IsNaN(dtSeconds) || math.IsInf(dtSeconds, 0) {
		return fmt.Errorf("rv32: invalid physics tick %v", dtSeconds)
	}
	if c.ClockHz == 0 {
		return fmt.Errorf("rv32: ClockHz must be non-zero")
	}
	cyclesFloat := c.cycleAccum + float64(c.ClockHz)*dtSeconds
	cycles := uint64(cyclesFloat)
	c.cycleAccum = cyclesFloat - float64(cycles)
	// Advance timers/IRQ sources first so a WFI in this tick can observe an IRQ
	// that became pending between physics ticks.
	c.stepPeripherals(dtSeconds)
	return c.StepCycles(cycles)
}

func (c *CoreRV32VM) stepPeripherals(dtSeconds float64) {
	for i := range c.Bus.MMIO {
		if c.Bus.MMIO[i].Device != nil {
			c.Bus.MMIO[i].Device.Step(dtSeconds)
		}
	}
}

// EvaluateIRQs samples the interrupt matrix and refreshes the mapped bits in
// mip. The previous mapped mask is cleared first so remapping a source cannot
// leave a stale CPU interrupt line asserted.
func (c *CoreRV32VM) EvaluateIRQs() {
	if c.Interrupts == nil {
		return
	}
	c.Interrupts.Refresh()
	active := c.Interrupts.CPUInterrupts()
	c.MIP = (c.MIP &^ c.lastIRQMask) | active
	c.lastIRQMask = active
}

func (c *CoreRV32VM) pendingIRQ() bool {
	c.EvaluateIRQs()
	return c.MIP&c.MIE != 0
}

// WaitingForInterrupt reports whether WFI has stalled the core.
func (c *CoreRV32VM) WaitingForInterrupt() bool { return c.isWaitingForInterrupt }

func (c *CoreRV32VM) vectorInterrupt() {
	c.MEPC = c.PC
	c.MCause = CauseMachineExternalInterrupt
	c.PC = c.MTVec
	if c.ISAFlags.ExtC {
		c.PC &^= 1
	} else {
		c.PC &^= 3
	}
	if c.MStatus&(1<<3) != 0 {
		c.MStatus |= 1 << 7
	} else {
		c.MStatus &^= 1 << 7
	}
	c.MStatus &^= 1 << 3
	c.MStatus = (c.MStatus &^ (3 << 11)) | (3 << 11)
	c.Trap = nil
}

var errTrapVector = errors.New("rv32: trap vectored")

func (c *CoreRV32VM) fetchTrap(cause uint32, pc, inst, addr uint32, detail string) error {
	if err := c.trap(cause, pc, inst, addr, detail); err != nil {
		return err
	}
	return errTrapVector
}

func (c *CoreRV32VM) fetchInstruction(pc uint32) (uint32, uint32, error) {
	if c.ISAFlags.ExtC {
		if pc&1 != 0 {
			return 0, 0, c.fetchTrap(CauseInstructionAddressMisaligned, pc, 0, pc, "odd PC with C enabled")
		}
		lo, err := c.Bus.Read16(pc)
		if err != nil {
			return 0, 0, c.fetchTrap(CauseInstructionAccessFault, pc, 0, pc, err.Error())
		}
		if lo&3 != 3 {
			return uint32(lo), 2, nil
		}
		hi, err := c.Bus.Read16(pc + 2)
		if err != nil {
			return 0, 0, c.fetchTrap(CauseInstructionAccessFault, pc, 0, pc, err.Error())
		}
		return uint32(lo) | uint32(hi)<<16, 4, nil
	}
	if pc&3 != 0 {
		return 0, 0, c.fetchTrap(CauseInstructionAddressMisaligned, pc, 0, pc, "unaligned PC with C disabled")
	}
	inst, err := c.Bus.Read32(pc)
	if err != nil {
		return 0, 0, c.fetchTrap(CauseInstructionAccessFault, pc, 0, pc, err.Error())
	}
	if inst&3 != 3 {
		return 0, 0, c.fetchTrap(CauseIllegalInstruction, pc, inst, 0, "compressed instruction with C disabled")
	}
	return inst, 4, nil
}

func (c *CoreRV32VM) stepOne() (bool, error) {
	c.Bus.Cycle = c.MCycle
	pc := c.PC
	inst, size, err := c.fetchInstruction(pc)
	if err != nil {
		if errors.Is(err, errTrapVector) {
			return false, nil
		}
		return false, err
	}
	rawWord := inst
	if size == 2 {
		expanded, derr := decompressRV32C(uint16(inst))
		if derr != nil {
			return false, c.trap(CauseIllegalInstruction, pc, rawWord, 0, derr.Error())
		}
		inst = expanded
	}

	opcode := inst & 0x7f
	rd := int((inst >> 7) & 0x1f)
	rs1 := int((inst >> 15) & 0x1f)
	rs2 := int((inst >> 20) & 0x1f)
	funct3 := (inst >> 12) & 7
	funct7 := (inst >> 25) & 0x7f
	nextPC := pc + size
	wfi := false

	switch opcode {
	case 0x37: // LUI
		if rd != 0 {
			c.Regs[rd] = inst & 0xfffff000
		}
	case 0x17: // AUIPC
		if rd != 0 {
			c.Regs[rd] = pc + (inst & 0xfffff000)
		}
	case 0x6f: // JAL
		imm := signExtend(immJ(inst), 21)
		target := pc + imm
		if !c.validInstructionTarget(target) {
			return false, c.trap(CauseInstructionAddressMisaligned, pc, inst, target, "JAL target misaligned")
		}
		if rd != 0 {
			c.Regs[rd] = pc + size
		}
		nextPC = target
	case 0x67: // JALR
		if funct3 != 0 {
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "invalid JALR funct3")
		}
		imm := signExtend(immI(inst), 12)
		target := (c.Regs[rs1] + imm) &^ 1
		if !c.validInstructionTarget(target) {
			return false, c.trap(CauseInstructionAddressMisaligned, pc, inst, target, "JALR target misaligned")
		}
		if rd != 0 {
			c.Regs[rd] = pc + size
		}
		nextPC = target
	case 0x63: // branches
		imm := signExtend(immB(inst), 13)
		target := pc + imm
		if !c.validInstructionTarget(target) {
			return false, c.trap(CauseInstructionAddressMisaligned, pc, inst, target, "branch target misaligned")
		}
		taken := false
		switch funct3 {
		case 0: // BEQ
			taken = c.Regs[rs1] == c.Regs[rs2]
		case 1: // BNE
			taken = c.Regs[rs1] != c.Regs[rs2]
		case 4: // BLT
			taken = int32(c.Regs[rs1]) < int32(c.Regs[rs2])
		case 5: // BGE
			taken = int32(c.Regs[rs1]) >= int32(c.Regs[rs2])
		case 6: // BLTU
			taken = c.Regs[rs1] < c.Regs[rs2]
		case 7: // BGEU
			taken = c.Regs[rs1] >= c.Regs[rs2]
		default:
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "invalid branch funct3")
		}
		if taken {
			nextPC = target
		}
	case 0x03: // loads
		imm := signExtend(immI(inst), 12)
		addr := c.Regs[rs1] + imm
		var size int
		switch funct3 {
		case 0, 4:
			size = 1
		case 1, 5:
			size = 2
		case 2:
			size = 4
		default:
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "invalid load funct3")
		}
		if addr%uint32(size) != 0 {
			return false, c.trap(CauseLoadAddressMisaligned, pc, inst, addr, "load address misaligned")
		}
		v, err := c.Bus.read(addr, size)
		if err != nil {
			return false, c.trap(CauseLoadAccessFault, pc, inst, addr, err.Error())
		}
		if rd != 0 {
			switch funct3 {
			case 0: // LB
				c.Regs[rd] = signExtend(v, 8)
			case 1: // LH
				c.Regs[rd] = signExtend(v, 16)
			case 2: // LW
				c.Regs[rd] = v
			case 4: // LBU
				c.Regs[rd] = v
			case 5: // LHU
				c.Regs[rd] = v
			}
		}
	case 0x23: // stores
		imm := signExtend(immS(inst), 12)
		addr := c.Regs[rs1] + imm
		var size int
		switch funct3 {
		case 0:
			size = 1
		case 1:
			size = 2
		case 2:
			size = 4
		default:
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "invalid store funct3")
		}
		if addr%uint32(size) != 0 {
			return false, c.trap(CauseStoreAddressMisaligned, pc, inst, addr, "store address misaligned")
		}
		if err := c.Bus.write(addr, size, c.Regs[rs2]); err != nil {
			return false, c.trap(CauseStoreAccessFault, pc, inst, addr, err.Error())
		}
	case 0x13: // OP-IMM
		if err := c.executeOpImm(inst, rd, rs1, funct3, funct7); err != nil {
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, err.Error())
		}
	case 0x33: // OP
		if err := c.executeOp(inst, rd, rs1, rs2, funct3, funct7); err != nil {
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, err.Error())
		}
	case 0x0f: // FENCE / FENCE.I
		if funct3 != 0 && funct3 != 1 {
			return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "invalid FENCE funct3")
		}
	case 0x73: // SYSTEM
		switch inst {
		case 0x00000073: // ECALL
			return false, c.trap(CauseECALLFromMMode, pc, inst, 0, "ecall")
		case 0x00100073: // EBREAK
			c.PC = nextPC
			c.Halted = true
			c.MCycle++
			return false, nil
		case 0x10500073: // WFI
			c.PC = nextPC
			c.MCycle++
			wfi = true
		case 0x30200073: // MRET (minimal machine-mode return)
			nextPC = c.MEPC
			if c.MStatus&(1<<7) != 0 {
				c.MStatus |= 1 << 3
			} else {
				c.MStatus &^= 1 << 3
			}
			c.MStatus |= 1 << 7
			c.MStatus &^= 3 << 11
			c.Trap = nil
		default:
			if funct3 != 0 {
				if err := c.executeCSR(inst, rd, rs1, funct3); err != nil {
					return false, c.trap(CauseIllegalInstruction, pc, inst, 0, err.Error())
				}
			} else {
				return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "unsupported SYSTEM instruction")
			}
		}
	default:
		return false, c.trap(CauseIllegalInstruction, pc, inst, 0, "unsupported opcode")
	}

	c.Regs[0] = 0
	if !wfi {
		c.PC = nextPC
		c.MCycle++
	}
	if c.RetireHook != nil {
		c.RetireHook(TraceEntry{PC: pc, RawWord: rawWord, RD: rd, NewValue: c.Regs[rd]})
	}
	return wfi, nil
}

func (c *CoreRV32VM) validInstructionTarget(target uint32) bool {
	if c.ISAFlags.ExtC {
		return target&1 == 0
	}
	return target&3 == 0
}

func (c *CoreRV32VM) executeOpImm(inst uint32, rd, rs1 int, funct3, funct7 uint32) error {
	imm := signExtend(immI(inst), 12)
	switch funct3 {
	case 0: // ADDI
		c.Regs[rd] = c.Regs[rs1] + imm
	case 2: // SLTI
		if int32(c.Regs[rs1]) < int32(imm) {
			c.Regs[rd] = 1
		} else {
			c.Regs[rd] = 0
		}
	case 3: // SLTIU
		if c.Regs[rs1] < imm {
			c.Regs[rd] = 1
		} else {
			c.Regs[rd] = 0
		}
	case 4: // XORI
		c.Regs[rd] = c.Regs[rs1] ^ imm
	case 6: // ORI
		c.Regs[rd] = c.Regs[rs1] | imm
	case 7: // ANDI
		c.Regs[rd] = c.Regs[rs1] & imm
	case 1: // SLLI
		shamt := (inst >> 20) & 0x1f
		if funct7 != 0 {
			return fmt.Errorf("invalid SLLI funct7")
		}
		c.Regs[rd] = c.Regs[rs1] << shamt
	case 5: // SRLI / SRAI
		shamt := (inst >> 20) & 0x1f
		switch funct7 {
		case 0:
			c.Regs[rd] = c.Regs[rs1] >> shamt
		case 0x20:
			c.Regs[rd] = uint32(int32(c.Regs[rs1]) >> shamt)
		default:
			return fmt.Errorf("invalid SRLI/SRAI funct7")
		}
	default:
		return fmt.Errorf("invalid OP-IMM funct3")
	}
	return nil
}

func (c *CoreRV32VM) executeOp(inst uint32, rd, rs1, rs2 int, funct3, funct7 uint32) error {
	if funct7 == 1 {
		if !c.ISAFlags.ExtM {
			return fmt.Errorf("RV32M instruction with M disabled")
		}
		return c.executeM(rd, c.Regs[rs1], c.Regs[rs2], funct3)
	}
	switch funct3 {
	case 0:
		switch funct7 {
		case 0:
			c.Regs[rd] = c.Regs[rs1] + c.Regs[rs2]
		case 0x20:
			c.Regs[rd] = c.Regs[rs1] - c.Regs[rs2]
		default:
			return fmt.Errorf("unsupported OP funct7 (RV32M disabled)")
		}
	case 1:
		if funct7 != 0 {
			return fmt.Errorf("invalid SLL funct7")
		}
		c.Regs[rd] = c.Regs[rs1] << (c.Regs[rs2] & 0x1f)
	case 2:
		if funct7 != 0 {
			return fmt.Errorf("invalid SLT funct7")
		}
		if int32(c.Regs[rs1]) < int32(c.Regs[rs2]) {
			c.Regs[rd] = 1
		} else {
			c.Regs[rd] = 0
		}
	case 3:
		if funct7 != 0 {
			return fmt.Errorf("invalid SLTU funct7")
		}
		if c.Regs[rs1] < c.Regs[rs2] {
			c.Regs[rd] = 1
		} else {
			c.Regs[rd] = 0
		}
	case 4:
		if funct7 != 0 {
			return fmt.Errorf("invalid XOR funct7")
		}
		c.Regs[rd] = c.Regs[rs1] ^ c.Regs[rs2]
	case 5:
		switch funct7 {
		case 0:
			c.Regs[rd] = c.Regs[rs1] >> (c.Regs[rs2] & 0x1f)
		case 0x20:
			c.Regs[rd] = uint32(int32(c.Regs[rs1]) >> (c.Regs[rs2] & 0x1f))
		default:
			return fmt.Errorf("invalid SRL/SRA funct7")
		}
	case 6:
		if funct7 != 0 {
			return fmt.Errorf("invalid OR funct7")
		}
		c.Regs[rd] = c.Regs[rs1] | c.Regs[rs2]
	case 7:
		if funct7 != 0 {
			return fmt.Errorf("invalid AND funct7")
		}
		c.Regs[rd] = c.Regs[rs1] & c.Regs[rs2]
	default:
		return fmt.Errorf("invalid OP funct3")
	}
	return nil
}

func (c *CoreRV32VM) executeM(rd int, a, b uint32, funct3 uint32) error {
	switch funct3 {
	case 0: // MUL
		c.Regs[rd] = a * b
	case 1: // MULH
		hi, _ := bits.Mul32(a, b)
		if a&0x80000000 != 0 {
			hi -= b
		}
		if b&0x80000000 != 0 {
			hi -= a
		}
		c.Regs[rd] = hi
	case 2: // MULHSU
		hi, _ := bits.Mul32(a, b)
		if a&0x80000000 != 0 {
			hi -= b
		}
		c.Regs[rd] = hi
	case 3: // MULHU
		hi, _ := bits.Mul32(a, b)
		c.Regs[rd] = hi
	case 4: // DIV
		if b == 0 {
			c.Regs[rd] = 0xffffffff
		} else if a == 0x80000000 && b == 0xffffffff {
			c.Regs[rd] = 0x80000000
		} else {
			c.Regs[rd] = uint32(int32(a) / int32(b))
		}
	case 5: // DIVU
		if b == 0 {
			c.Regs[rd] = 0xffffffff
		} else {
			c.Regs[rd] = a / b
		}
	case 6: // REM
		if b == 0 {
			c.Regs[rd] = a
		} else if a == 0x80000000 && b == 0xffffffff {
			c.Regs[rd] = 0
		} else {
			c.Regs[rd] = uint32(int32(a) % int32(b))
		}
	case 7: // REMU
		if b == 0 {
			c.Regs[rd] = a
		} else {
			c.Regs[rd] = a % b
		}
	default:
		return fmt.Errorf("invalid RV32M funct3")
	}
	return nil
}

func (c *CoreRV32VM) executeCSR(inst uint32, rd, rs1 int, funct3 uint32) error {
	csr := (inst >> 20) & 0xfff
	old, ok := c.readCSR(csr)
	if !ok {
		return fmt.Errorf("unsupported CSR 0x%03x", csr)
	}
	src := c.Regs[rs1]
	write := true
	switch funct3 {
	case 1: // CSRRW
	case 2: // CSRRS
		write = rs1 != 0
		src = old | src
	case 3: // CSRRC
		write = rs1 != 0
		src = old &^ src
	case 5: // CSRRWI
		src = uint32(rs1)
	case 6: // CSRRSI
		src = old | uint32(rs1)
		write = rs1 != 0
	case 7: // CSRRCI
		src = old &^ uint32(rs1)
		write = rs1 != 0
	default:
		return fmt.Errorf("invalid CSR funct3")
	}
	if write {
		c.writeCSR(csr, src)
	}
	if rd != 0 {
		c.Regs[rd] = old
	}
	return nil
}

func (c *CoreRV32VM) readCSR(csr uint32) (uint32, bool) {
	switch csr {
	case 0x300:
		return c.MStatus, true
	case 0x304:
		return c.MIE, true
	case 0x305:
		return c.MTVec, true
	case 0x341:
		return c.MEPC, true
	case 0x342:
		return c.MCause, true
	case 0x344:
		return c.MIP, true
	case 0xb00:
		return uint32(c.MCycle), true
	case 0xb80:
		return uint32(c.MCycle >> 32), true
	default:
		return 0, false
	}
}

func (c *CoreRV32VM) writeCSR(csr, value uint32) {
	switch csr {
	case 0x300:
		c.MStatus = value
	case 0x304:
		c.MIE = value
	case 0x305:
		c.MTVec = value
	case 0x341:
		c.MEPC = value
	case 0x342:
		c.MCause = value
	case 0x344:
		c.MIP = value
	case 0xb00:
		c.MCycle = (c.MCycle &^ 0xffffffff) | uint64(value)
	case 0xb80:
		c.MCycle = (c.MCycle & 0xffffffff) | uint64(value)<<32
	}
}

func signExtend(v uint32, bits uint) uint32 {
	shift := 32 - bits
	return uint32(int32(v<<shift) >> shift)
}

func immI(inst uint32) uint32 { return inst >> 20 }

func immS(inst uint32) uint32 {
	return ((inst >> 25) << 5) | ((inst >> 7) & 0x1f)
}

func immB(inst uint32) uint32 {
	return ((inst >> 31) << 12) |
		(((inst >> 7) & 1) << 11) |
		(((inst >> 25) & 0x3f) << 5) |
		(((inst >> 8) & 0xf) << 1)
}

func immJ(inst uint32) uint32 {
	return ((inst >> 31) << 20) |
		(((inst >> 12) & 0xff) << 12) |
		(((inst >> 20) & 1) << 11) |
		(((inst >> 21) & 0x3ff) << 1)
}

func (c *CoreRV32VM) trap(cause uint32, pc, inst, addr uint32, detail string) error {
	te := &TrapError{
		PC:          pc,
		Cause:       cause,
		Address:     addr,
		Value:       inst,
		Instruction: inst,
		Detail:      detail,
	}
	c.MEPC = pc
	c.MCause = cause
	c.Trap = te
	if !c.HaltOnTrap && c.MTVec != 0 {
		// Direct-mode vectoring. The handler owns the return address in mepc;
		// firmware advances it before MRET when appropriate.
		c.PC = c.MTVec
		c.Halted = false
		if c.MStatus&(1<<3) != 0 {
			c.MStatus |= 1 << 7
		} else {
			c.MStatus &^= 1 << 7
		}
		c.MStatus &^= 1 << 3
		c.MStatus = (c.MStatus &^ (3 << 11)) | (3 << 11)
		return nil
	}
	c.Halted = true
	return te
}
