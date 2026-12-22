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
package main

import (
	"fmt"
	"os"
	"runtime"

	"github.com/kelindar/gocc"
	"github.com/kelindar/gocc/internal/config"
	"github.com/spf13/cobra"
)

func init() {
	command.PersistentFlags().StringP("output", "o", "", "output directory of generated files")
	command.PersistentFlags().StringSliceP("machine-option", "m", nil, "machine option for clang")
	command.PersistentFlags().StringSlice("compiler-option", nil, "raw compiler option for clang")
	command.PersistentFlags().IntP("optimize-level", "O", 0, "optimization level for clang")
	command.PersistentFlags().StringP("arch", "a", "amd64", "target architecture to use")
	command.PersistentFlags().StringP("package", "p", "", "go package name to use for the stubs")
	command.PersistentFlags().StringP("suffix", "s", "", "suffix to add to the generated files")
	command.PersistentFlags().String("function-suffix", "", "suffix to add to the generated functions")
	command.PersistentFlags().String("server", "", "address of a gocc webserver to compile on, instead of this machine (default: $GOCC_SERVER)")
	command.PersistentFlags().BoolP("local", "l", false, "compile on this machine even when a server is given")
	command.PersistentFlags().Bool("with-os-tag", false, "generate OS-specific build tags")
	command.PersistentFlags().Bool("with-internal-functions", false, "enable compiler-emitted internal helper functions (experimental)")
}

func main() {
	if err := command.Execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var command = &cobra.Command{
	Use:  "gocc source [-o output_directory]",
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		output, _ := cmd.PersistentFlags().GetString("output")
		if output == "" {
			var err error
			if output, err = os.Getwd(); err != nil {
				exit(err)
			}
		}

		var options []string
		machineOptions, _ := cmd.PersistentFlags().GetStringSlice("machine-option")
		for _, m := range machineOptions {
			options = append(options, "-m"+m)
		}
		compilerOptions, _ := cmd.PersistentFlags().GetStringSlice("compiler-option")
		options = append(options, compilerOptions...)

		// Load the architecture
		target, _ := cmd.PersistentFlags().GetString("arch")
		optimizeLevel, _ := cmd.PersistentFlags().GetInt("optimize-level")
		options = append(options, fmt.Sprintf("-O%d", optimizeLevel))
		packageName, _ := cmd.PersistentFlags().GetString("package")
		suffix, _ := cmd.PersistentFlags().GetString("suffix")
		functionSuffix, _ := cmd.PersistentFlags().GetString("function-suffix")
		withOsTag, _ := cmd.PersistentFlags().GetBool("with-os-tag")
		withInternalFunctions, _ := cmd.PersistentFlags().GetBool("with-internal-functions")

		// Compile on this machine unless a server is given.
		server, _ := cmd.PersistentFlags().GetString("server")
		if server == "" {
			server = os.Getenv("GOCC_SERVER")
		}
		if local, _ := cmd.PersistentFlags().GetBool("local"); local || server == "" {
			if err := compileLocally(target, args[0], output, suffix, functionSuffix, packageName, withOsTag, withInternalFunctions, options...); err != nil {
				exit(err)
			}
			return
		}

		remote := gocc.Remote{
			Server:                server,
			Token:                 os.Getenv("GOCC_TOKEN"),
			Arch:                  target,
			Source:                args[0],
			Output:                output,
			Package:               packageName,
			Suffix:                suffix,
			FuncSuffix:            functionSuffix,
			Options:               options,
			WithInternalFunctions: withInternalFunctions,
		}
		if withOsTag {
			// the tag of this machine, not of the one compiling
			remote.OS = runtime.GOOS
		}
		if err := remote.Translate(); err != nil {
			exit(err)
		}
	},
}

func compileLocally(target, source, outputDir, suffix, functionSuffix, packageName string, withOsTag, withInternalFunctions bool, options ...string) error {
	arch, err := config.For(target)
	if err != nil {
		exit(err)
	}

	if withOsTag {
		arch.BuildTags += fmt.Sprintf(" && %s", runtime.GOOS)
	}

	local, err := gocc.NewLocalWithSuffix(arch, source, outputDir, suffix, functionSuffix, packageName, options...)
	if err != nil {
		return err
	}
	local.WithInternalFunctions = withInternalFunctions

	return local.Translate()
}

func exit(err error) {
	_, _ = fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
