package node

import (
	"errors"
	"fmt"
	"math"
	"net"
	"reflect"
	"strconv"
	"strings"
)

// ValidateNumericFields checks new or changed local values, so editing an
// unrelated field does not require repairing old data. A nil before checks
// all numeric fields in the input.
func ValidateNumericFields[T Node | Profile](after, before *T) error {
	return validateNumericFields(reflect.ValueOf(after), reflect.ValueOf(before))
}

func validateNumericFields(after, before reflect.Value) error {
	switch after.Kind() {
	case reflect.Pointer:
		if !after.IsNil() {
			return validateNumericFields(after.Elem(), reflect.Indirect(before))
		}
	case reflect.Map:
		// Only maps of model objects contain tagged fields. Tags and arbitrary
		// user resources are data, including when their keys match field names.
		if after.Type().Elem().Kind() != reflect.Pointer {
			return nil
		}
		for iter := after.MapRange(); iter.Next(); {
			if err := validateNumericFields(iter.Value(), before.MapIndex(iter.Key())); err != nil {
				return fmt.Errorf("%q: %w", iter.Key().String(), err)
			}
		}
	case reflect.Struct:
		if !before.IsValid() {
			before = reflect.Zero(after.Type())
		}
		for i := range after.NumField() {
			field := after.Type().Field(i)
			if !field.IsExported() {
				continue
			}
			value, old := after.Field(i), before.Field(i)
			if field.Tag.Get("type") == "uint" {
				if value.String() != old.String() {
					if err := validateUint(after.Type(), field, value.String()); err != nil {
						return err
					}
				}
			} else if err := validateNumericFields(value, old); err != nil {
				if field.Anonymous {
					return err
				}
				name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func validateUint(owner reflect.Type, field reflect.StructField, value string) error {
	if value == "" || IsUnsetValue(value) {
		return nil
	}

	// Keep the bounds of the consumers: Ignition uses Go ints for
	// partitions, Linux IFLA_MTU is u32, and IpCIDR6 builds an IPv6 mask.
	maximum := uint64(math.MaxUint)
	switch {
	case owner == reflect.TypeFor[Partition]():
		maximum = math.MaxInt
	case owner == reflect.TypeFor[NetDev]() && field.Name == "MTU":
		maximum = math.MaxUint32
	case owner == reflect.TypeFor[NetDev]() && field.Name == "PrefixLen6":
		maximum = net.IPv6len * 8
	}

	// Atoi in the disk and IPv6 consumers accepts a leading plus and
	// leading zeros. Keep the original spelling in nodes.conf.
	n, err := strconv.ParseUint(strings.TrimPrefix(value, "+"), 10, strconv.IntSize)
	name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
	if errors.Is(err, strconv.ErrRange) || n > maximum {
		return fmt.Errorf("invalid %s %q: exceeds maximum %d", name, value, maximum)
	}
	if err != nil {
		return fmt.Errorf("invalid %s %q: expected a non-negative decimal integer", name, value)
	}
	return nil
}
