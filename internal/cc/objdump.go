package cc

import (
	"context"

	"github.com/kelindar/gocc/internal/asm"
	"github.com/kelindar/gocc/internal/config"
)

type Disassembler struct {
	arch         *config.Arch
	disassembler []string
}

func NewDisassembler(arch *config.Arch) (*Disassembler, error) {
	var (
		dasm    []string
		objdump string
		err     error
	)

	objdump, err = config.FindClangObjdump()
	if err != nil {
		return nil, err
	}
	dasm = append(dasm, objdump)

	return &Disassembler{
		arch:         arch,
		disassembler: dasm,
	}, nil
}

// Disassemble disassembles the object file. The disassembler is killed when
// ctx ends.
func (d *Disassembler) Disassemble(ctx context.Context, assemblyPath, objectPath string) ([]asm.Function, error) {
	// Parse the assembly file
	assembly, err := asm.ParseAssembly(d.arch, assemblyPath)
	if err != nil {
		return nil, err
	}

	disasm, err := asm.NewObjectDecoder(d.arch, objectPath)
	if err != nil {
		return nil, err
	}

	disassembler := d.disassembler
	if d.arch.Disassembler != nil {
		disassembler = append(disassembler, d.arch.Disassembler...)
	}
	disassembler = append(disassembler, "-d", objectPath)

	// Run the disassembler
	dump, err := runCommandAndLog(ctx, disassembler[0], disassembler[1:]...)
	if err != nil {
		return nil, err
	}

	// Parse the object dump and map machine code to assembly
	err = asm.ParseClangObjectDump(d.arch, dump, assembly, disasm)
	if err != nil {
		return nil, err
	}

	return assembly, nil
}
