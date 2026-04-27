package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/cemremengu/pdf2md"
	"github.com/urfave/cli/v3"
)

type convertFunc func([]byte) ([]byte, error)

func main() {
	cmd := newCommand(pdf2md.Convert)
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "pdf2md: %v\n", err)
		os.Exit(1)
	}
}

func newCommand(convert convertFunc) *cli.Command {
	return &cli.Command{
		Name:      "pdf2md",
		Usage:     "convert PDF files to Markdown",
		UsageText: "pdf2md [options] INPUT",
		ArgsUsage: "INPUT",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:      "output",
				Aliases:   []string{"o"},
				Usage:     "write Markdown to `FILE`",
				TakesFile: true,
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			return runConvert(cmd, convert)
		},
	}
}

func runConvert(cmd *cli.Command, convert convertFunc) error {
	if cmd.NArg() != 1 {
		return fmt.Errorf("expected exactly one input PDF argument")
	}

	inputPath := cmd.Args().First()
	input, err := readInput(cmd.Root().Reader, inputPath)
	if err != nil {
		return err
	}

	output, err := convert(input)
	if err != nil {
		return fmt.Errorf("convert PDF: %w", err)
	}

	outputPath := cmd.String("output")
	if outputPath == "" {
		if _, err := cmd.Root().Writer.Write(output); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
		return nil
	}

	if err := os.WriteFile(outputPath, output, 0o644); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func readInput(stdin io.Reader, inputPath string) ([]byte, error) {
	if inputPath == "-" {
		input, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return input, nil
	}

	input, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	return input, nil
}
