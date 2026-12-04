package rv32vm

import (
	"fmt"
	"io"
	"os"
)

var abiRegisterNames = [32]string{
	"zero", "ra", "sp", "gp", "tp", "t0", "t1", "t2",
	"s0", "s1", "a0", "a1", "a2", "a3", "a4", "a5",
	"a6", "a7", "s2", "s3", "s4", "s5", "s6", "s7",
	"s8", "s9", "s10", "s11", "t3", "t4", "t5", "t6",
}

// SymbolAt returns the ELF function/symbol containing addr. Symbols with a
// zero size are treated as labels at their exact start address.
func (c *CoreRV32VM) SymbolAt(addr uint32) (ELFSymbol, bool) {
	var best ELFSymbol
	found := false
	for _, sym := range c.Symbols {
		if sym.Addr > addr {
			continue
		}
		if sym.Size != 0 && addr >= sym.Addr+sym.Size {
			continue
		}
		if !found || sym.Addr > best.Addr {
			best = sym
			found = true
		}
	}
	return best, found
}

func (c *CoreRV32VM) symbolLabel(addr uint32) string {
	if sym, ok := c.SymbolAt(addr); ok {
		return fmt.Sprintf("%s+0x%x", sym.Name, addr-sym.Addr)
	}
	return "unknown"
}

// DumpState writes the ABI register view, the top 16 stack words, and the
// resolved symbol for the current PC. It is intentionally useful in a failing
// test without requiring a debugger.
func (c *CoreRV32VM) DumpState(writers ...io.Writer) {
	var w io.Writer = os.Stdout
	if len(writers) > 0 && writers[0] != nil {
		w = writers[0]
	}
	fmt.Fprintf(w, "PC=0x%08x (%s) MCycle=%d Halted=%v\n", c.PC, c.symbolLabel(c.PC), c.MCycle, c.Halted)
	for i := 0; i < 32; i += 4 {
		fmt.Fprintf(w, "%4s=0x%08x %4s=0x%08x %4s=0x%08x %4s=0x%08x\n",
			abiRegisterNames[i], c.Regs[i],
			abiRegisterNames[i+1], c.Regs[i+1],
			abiRegisterNames[i+2], c.Regs[i+2],
			abiRegisterNames[i+3], c.Regs[i+3])
	}
	sp := c.Regs[2]
	for i := 0; i < 16; i++ {
		addr := sp + uint32(i*4)
		v, err := c.Bus.Read32(addr)
		if err != nil {
			fmt.Fprintf(w, "[sp+0x%02x] = <unmapped 0x%08x>\n", i*4, addr)
			continue
		}
		fmt.Fprintf(w, "[sp+0x%02x] = 0x%08x\n", i*4, v)
	}
	if c.Trap != nil {
		fmt.Fprintf(w, "TRAP: %s\n", c.Trap.Error())
	}
}
