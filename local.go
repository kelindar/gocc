// Copyright 2022 gorse Project Authors
// Copyright 2023 Roman Atachiants
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package gocc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kelindar/gocc/internal/asm"
	"github.com/kelindar/gocc/internal/cc"
	"github.com/kelindar/gocc/internal/config"
)

// Local translates a C file to Go assembly
type Local struct {
	Arch       *config.Arch
	Clang      *cc.Compiler
	ObjDump    *cc.Disassembler
	Source     string
	FuncSuffix string
	Assembly   string
	Object     string
	GoAssembly string
	GoStub     string
	Package    string
	Options    []string
	// WithInternalFunctions enables the compiler and ABI conventions required
	// for C functions that call compiler-emitted helper functions.
	WithInternalFunctions bool
}

func appendCompilerOption(options []string, option string) []string {
	if slices.Contains(options, option) {
		return options
	}
	return append(options, option)
}

func (t *Local) compilerOptions() []string {
	options := slices.Clone(t.Options)
	if !t.WithInternalFunctions {
		return options
	}

	if t.Arch.Name == "arm64" {
		// The ARM64 assembly rewrite moves Clang's X29 and X20 allocations to
		// these registers, so keep them unavailable during register allocation.
		options = appendCompilerOption(options, "-ffixed-x25")
		options = appendCompilerOption(options, "-ffixed-x26")
	}
	options = appendCompilerOption(options, "-mno-stackrealign")
	options = appendCompilerOption(options, "-fomit-frame-pointer")
	return options
}

func validateInternalFunctionOptIn(functions []asm.Function, enabled bool) error {
	if enabled {
		return nil
	}

	for _, function := range functions {
		if function.Internal {
			continue
		}
		for _, line := range function.Lines {
			target, ok := asm.BranchTarget(line)
			if !ok {
				continue
			}
			return fmt.Errorf(
				"C function %q calls %q; pass --with-internal-functions to enable C helper calls",
				function.Name, target,
			)
		}
	}

	return nil
}

// NewLocal creates a new translator that uses locally installed toolchain
func NewLocal(arch *config.Arch, source, outputDir, packageName string, options ...string) (*Local, error) {
	return NewLocalWithSuffix(arch, source, outputDir, "", "", packageName, options...)
}

// NewLocalWithSuffix adds independent suffixes to file and function names.
func NewLocalWithSuffix(arch *config.Arch, source, outputDir, suffix, functionSuffix, packageName string, options ...string) (*Local, error) {
	sourceExt := filepath.Ext(source)
	noExtSourcePath := source[:len(source)-len(sourceExt)]
	noExtSourceBase := filepath.Base(noExtSourcePath)
	clang, err := cc.NewCompiler(arch)
	if err != nil {
		return nil, err
	}

	objdump, err := cc.NewDisassembler(arch)
	if err != nil {
		return nil, err
	}

	if packageName == "" {
		packageName = packageOf(outputDir)
	}

	return &Local{
		Arch:       arch,
		Clang:      clang,
		ObjDump:    objdump,
		Source:     source,
		FuncSuffix: functionSuffix,
		Assembly:   fmt.Sprintf("%s.s", noExtSourcePath),
		Object:     fmt.Sprintf("%s.o", noExtSourcePath),
		GoAssembly: filepath.Join(outputDir, fmt.Sprintf("%s%s.s", noExtSourceBase, suffix)),
		GoStub:     filepath.Join(outputDir, fmt.Sprintf("%s%s.go", noExtSourceBase, suffix)),
		Package:    packageName,
		Options:    options,
	}, nil
}

// packageOf returns the package name to use for files written to a
// directory when none is given: the name of the directory.
func packageOf(outputDir string) string {
	if abs, err := filepath.Abs(outputDir); err == nil {
		outputDir = abs
	}
	return filepath.Base(outputDir)
}

// Translate translates the source file to Go assembly
func (t *Local) Translate() error {
	return t.TranslateContext(context.Background())
}

// TranslateContext translates the source file to Go assembly. The compiler
// and the disassembler are killed when ctx ends.
func (t *Local) TranslateContext(ctx context.Context) error {
	functions, err := cc.Parse(t.Source)
	if err != nil {
		return err
	}
	compilerOptions := t.compilerOptions()

	// Compile the source file to assembly
	if err := t.Clang.Compile(ctx, t.Source, t.Assembly, t.Object, compilerOptions...); err != nil {
		return err
	}

	// Disassemble the object file and extract machine code
	assembly, err := t.ObjDump.Disassemble(ctx, t.Assembly, t.Object)
	if err != nil {
		return err
	}

	foundMapping := false
	preserveCABI := t.WithInternalFunctions || slices.Contains(compilerOptions, "-fomit-frame-pointer")
	annotatedNames := make(map[string]struct{}, len(functions))
	for _, function := range functions {
		annotatedNames[function.Name] = struct{}{}
	}
	// Map the machine code to the assembly one
	for _, v := range assembly {
		assemblyName := v.Name
		idx := slices.IndexFunc(functions, func(cFn asm.Function) bool {
			return assemblyName == cFn.Name
		})
		if idx == -1 {
			// try one more time without the underscore prefix
			assemblyName := strings.TrimPrefix(assemblyName, "_")
			idx = slices.IndexFunc(functions, func(cFn asm.Function) bool {
				return assemblyName == cFn.Name
			})
		}
		if idx == -1 {
			// Keep compiler-emitted helper functions only when explicitly enabled.
			// They use the C register ABI internally and are intentionally omitted
			// from the generated Go stub.
			if _, annotated := annotatedNames[assemblyName]; !annotated && t.WithInternalFunctions {
				v.Internal = true
				functions = append(functions, v)
			}
			continue
		}
		foundMapping = true

		functions[idx].Consts = v.Consts
		functions[idx].Lines = v.Lines
		functions[idx].PreserveCABI = preserveCABI
	}

	_ = t.Close()

	if !foundMapping {
		return errors.New("cannot find mapping to machine code")
	}
	if err := validateInternalFunctionOptIn(functions, t.WithInternalFunctions); err != nil {
		return err
	}

	// apply the function suffix, this needs to be done after the mapping
	for i := range functions {
		functions[i].GoFunc.Name += t.FuncSuffix
		for j := range functions[i].Variants {
			functions[i].Variants[j].Name += t.FuncSuffix
		}
	}

	meta := asm.GeneratorMeta{
		ClangVersion: t.Clang.Version(),
		Options:      compilerOptions,
	}

	// Generate the assembly first: it performs the final validation, and a
	// rejected translation must not leave a stub without an implementation.
	if err := asm.GenerateFile(t.Arch, t.GoAssembly, t.Source, functions, meta); err != nil {
		return err
	}

	// Generate the Go stubs for the functions
	return asm.GenerateGoStubs(t.Arch, t.Package, t.GoStub, functions)
}

// Output returns the generated files, named without their directory.
func (t *Local) Output() (*CompileResult, error) {
	goFile, err := os.ReadFile(t.GoStub)
	if err != nil {
		return nil, err
	}

	asmFile, err := os.ReadFile(t.GoAssembly)
	if err != nil {
		return nil, err
	}

	return &CompileResult{
		Asm: File{Name: filepath.Base(t.GoAssembly), Body: asmFile},
		Go:  File{Name: filepath.Base(t.GoStub), Body: goFile},
	}, nil
}

// Cleanup cleans up the temporary files
func (t *Local) Close() error {
	return errors.Join(
		os.Remove(t.Assembly),
		os.Remove(t.Object),
	)
}
