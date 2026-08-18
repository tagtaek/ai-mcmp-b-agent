package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func DecodeStrict[T any](reader io.Reader) (T, error) {
	var value T
	data, err := io.ReadAll(reader)
	if err != nil {
		return value, fmt.Errorf("read JSON: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return value, fmt.Errorf("decode JSON: %w", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return value, fmt.Errorf("decode JSON: multiple top-level values are not allowed")
		}
		return value, fmt.Errorf("decode trailing JSON: %w", err)
	}
	if err := validateExactFieldNames(data, value); err != nil {
		return value, fmt.Errorf("decode JSON: %w", err)
	}
	return value, nil
}

func DecodeFile[T any](path string) (T, error) {
	var zero T
	file, err := os.Open(path)
	if err != nil {
		return zero, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	value, err := DecodeStrict[T](file)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", path, err)
	}
	return value, nil
}

func Encode(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}

func EncodeFile(path string, value any) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := Encode(file, value); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}
