# RV32I compliance fixtures

Drop the official `rv32ui-p-*` ELF binaries here. `TestRV32UIComplianceELFIfPresent`
discovers them, loads each one through `debug/elf`, and runs it with the
`tohost` protocol. If this directory has no matching ELF files, the test skips
with an explicit message; it never downloads or generates binaries implicitly.
