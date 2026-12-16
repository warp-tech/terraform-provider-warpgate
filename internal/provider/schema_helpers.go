package provider

import (
	"sort"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const rateLimitBytesPerSecondKey = "rate_limit_bytes_per_second"

func optionalIntPointer(d *schema.ResourceData, key string) *int {
	if !configuredValueExists(d, key) {
		return nil
	}

	intValue := d.Get(key).(int)
	return &intValue
}

func optionalInt64Pointer(d *schema.ResourceData, key string) *int64 {
	if !configuredValueExists(d, key) {
		return nil
	}

	intValue := int64(d.Get(key).(int))
	return &intValue
}

func optionalBoolPointer(d *schema.ResourceData, key string) *bool {
	if !configuredValueExists(d, key) {
		return nil
	}

	boolValue := d.Get(key).(bool)
	return &boolValue
}

func optionalStringPointer(d *schema.ResourceData, key string) *string {
	if !configuredValueExists(d, key) {
		return nil
	}

	stringValue := d.Get(key).(string)
	return &stringValue
}

func optionalFloat64Pointer(d *schema.ResourceData, key string) *float64 {
	if !configuredValueExists(d, key) {
		return nil
	}

	floatValue := d.Get(key).(float64)
	return &floatValue
}

// optionalStringSetPointer returns the configured set, sorted, or nil when the
// attribute is not configured. An explicitly empty set gives an empty list.
func optionalStringSetPointer(d *schema.ResourceData, key string) *[]string {
	if !configuredValueExists(d, key) {
		return nil
	}

	values := []string{}
	for _, value := range d.Get(key).(*schema.Set).List() {
		values = append(values, value.(string))
	}
	sort.Strings(values)

	return &values
}

func stringsToAny(values []string) []any {
	result := make([]any, len(values))
	for i, value := range values {
		result[i] = value
	}

	return result
}

func configuredValueExists(d *schema.ResourceData, key string) bool {
	return configuredValueAtPath(d, cty.GetAttrPath(key))
}

// configuredValueAtPath reports whether the configuration sets the value at
// path, which may be nested in a block.
func configuredValueAtPath(d *schema.ResourceData, path cty.Path) bool {
	value, diags := d.GetRawConfigAt(path)
	if diags.HasError() {
		return false
	}

	return value.IsKnown() && !value.IsNull()
}

func setOptionalInt(d *schema.ResourceData, key string, value *int) error {
	return d.Set(key, value)
}

func setOptionalInt64(d *schema.ResourceData, key string, value *int64) error {
	return d.Set(key, value)
}
