package config

import (
	"fmt"
	"path"
	"strings"
)

type PositiveInt int

func (p *PositiveInt) Int() int {
	return int(*p)
}

func (p *PositiveInt) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch v := raw.(type) {
	case int:
		if v <= 0 {
			return fmt.Errorf("value must be positive")
		}
		*p = PositiveInt(v)
		return nil

	case int64:
		if v <= 0 {
			return fmt.Errorf("value must be positive")
		}
		*p = PositiveInt(v)
		return nil

	default:
		return fmt.Errorf("invalid positive integer %v", raw)
	}
}

type NonNegativeInt int

func (n *NonNegativeInt) Int() int {
	return int(*n)
}

func (n *NonNegativeInt) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch v := raw.(type) {
	case int:
		if v < 0 {
			return fmt.Errorf("value must be non-negative")
		}
		*n = NonNegativeInt(v)
		return nil

	case int64:
		if v < 0 {
			return fmt.Errorf("value must be non-negative")
		}
		*n = NonNegativeInt(v)
		return nil

	default:
		return fmt.Errorf("invalid non-negative integer %v", raw)
	}
}

type URLString string

func (u *URLString) String() string {
	return string(*u)
}

func (u *URLString) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch v := raw.(type) {
	case string:
		s := URLString(v)
		if s == "" {
			*u = s
			return nil
		}
		if !strings.Contains(string(s), "://") {
			return fmt.Errorf("invalid URL string %q: missing scheme (e.g., http://)", s)
		}
		*u = s
		return nil

	default:
		return fmt.Errorf("invalid URL string %v", raw)
	}
}

type PathString string

func (p *PathString) String() string {
	return string(*p)
}

func (p *PathString) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch v := raw.(type) {
	case string:
		if err := validatePathString(v); err != nil {
			return err
		}

		*p = PathString(v)
		return nil

	default:
		return fmt.Errorf("invalid path string %v", raw)
	}
}

func validatePathString(path string) error {
	if path == "" {
		return nil
	}

	if strings.Contains(path, `\\`) {
		return fmt.Errorf("invalid path string %q: contains consecutive backslashes", path)
	}

	if strings.Contains(path, "//") {
		return fmt.Errorf("invalid path string %q: contains consecutive forward slashes", path)
	}

	for _, r := range path {
		if r < 0x20 {
			return fmt.Errorf("invalid path string %q: contains control character %q", path, r)
		}

		switch r {
		// Windows-illegal characters: < > : " | ? *
		case '<', '>', ':', '"', '|', '?', '*':
			return fmt.Errorf("invalid path string %q: contains illegal path character %q", path, r)
		}
	}

	return nil
}

func (p *PathString) IsAbsolute() bool {
	return path.IsAbs(string(*p))
}
