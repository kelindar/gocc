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

package asm

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/kelindar/gocc/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestGenerate(t *testing.T) {
	b, err := os.ReadFile("../../fixtures/test_avx.json")
	assert.NoError(t, err)

	var fn []Function
	assert.NoError(t, json.Unmarshal(b, &fn))

	asm, err := Generate(config.AMD64(), "", fn, GeneratorMeta{})
	assert.NoError(t, err)

	assert.Contains(t, string(asm), "GLOBL LCPI0_0<>(SB), (RODATA|NOPTR), $32")
	assert.Contains(t, string(asm), "TEXT ·uint8_mul(SB), NOSPLIT, $0-32")
}

func TestGenerateInternalFunctionsUseNoFrame(t *testing.T) {
	for _, arch := range []*config.Arch{config.AMD64(), config.ARM64()} {
		t.Run(arch.Name, func(t *testing.T) {
			generated, err := Generate(arch, "", []Function{{
				Name:     "helper",
				Internal: true,
				Lines:    []Line{{Disassembled: "RET"}},
			}}, GeneratorMeta{})
			assert.NoError(t, err)
			assert.Contains(t, string(generated), "TEXT helper<>(SB), NOSPLIT|NOFRAME, $0-0")
		})
	}
}

// cmd/asm allocates 16 bytes on top of an arm64 frame: the return address at
// 0(RSP) and, at the very top, the frame pointer saved by the calling Go
// function. The C frame starts at 16(RSP), so the frame has to be declared 16
// bytes larger for it to end below that frame pointer.
func TestGenerateArm64FrameEndsBelowCallerFramePointer(t *testing.T) {
	functions := []Function{
		{Name: "framed", LocalsSize: 32, Lines: []Line{{Disassembled: "RET"}}},
		{Name: "frameless", Lines: []Line{{Disassembled: "RET"}}},
	}

	generated, err := Generate(config.ARM64(), "", functions, GeneratorMeta{})
	assert.NoError(t, err)
	assert.Contains(t, string(generated), "TEXT ·framed(SB), 0, $48-0")
	assert.Contains(t, string(generated), "TEXT ·frameless(SB), NOSPLIT, $0-0")

	generated, err = Generate(config.AMD64(), "", functions, GeneratorMeta{})
	assert.NoError(t, err)
	assert.Contains(t, string(generated), "TEXT ·framed(SB), 0, $32-0")
}

func TestMixedRegisters(t *testing.T) {
	for _, arch := range []*config.Arch{config.AMD64(), config.ARM64()} {
		t.Run(arch.Name, func(t *testing.T) {
			fn := Function{Name: "mixed"}
			for _, reg := range arch.Registers {
				fn.Params = append(fn.Params, Param{Name: "arg" + reg, Type: "uint64_t"})
			}
			fn.Params = append(fn.Params, Param{Name: "scale", Type: "float"})
			out, err := Generate(arch, "", []Function{fn}, GeneratorMeta{})
			assert.NoError(t, err)
			assert.Contains(t, string(out), "(FP), "+arch.FloatRegisters[0])
			fn.Params = append(fn.Params, Param{Name: "extra", Type: "uint64_t"})
			_, err = Generate(arch, "", []Function{fn}, GeneratorMeta{})
			assert.ErrorContains(t, err, "generic parameters")
		})
	}
}
