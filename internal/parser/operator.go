package parser

import "fmt"

// GetOperatorFunc returns a predicate function for the given operator and value.
func GetOperatorFunc(operator string, value string) (func(interface{}) bool, error) {
	var val int32
	_, err := fmt.Sscanf(value, "%d", &val)
	if err != nil {
		return nil, fmt.Errorf("invalid value for operator: %v", err)
	}
	switch operator {
	case ">":
		return func(v interface{}) bool { return v.(int32) > val }, nil
	case "<":
		return func(v interface{}) bool { return v.(int32) < val }, nil
	case ">=":
		return func(v interface{}) bool { return v.(int32) >= val }, nil
	case "<=":
		return func(v interface{}) bool { return v.(int32) <= val }, nil
	case "==":
		return func(v interface{}) bool { return v.(int32) == val }, nil
	default:
		return nil, fmt.Errorf("unsupported operator: %s", operator)
	}
}
