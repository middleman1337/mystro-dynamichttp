package webserver

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
)

const (
	lettersMixed  = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	lettersAlpha  = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	lettersNumber = "0123456789"
)

// ApplyTransforms puts a value through the transformations of the
// configuration, in the order the configuration names them.
func ApplyTransforms(data []byte, transforms []Transform) ([]byte, error) {
	result := data
	for _, step := range transforms {
		switch strings.ToLower(step.Function) {
		case "base64":
			result = []byte(base64.StdEncoding.EncodeToString(result))
		case "prepend":
			if len(step.Parameters) != 1 {
				return nil, errors.New("prepend needs exactly one parameter")
			}
			result = append([]byte(step.Parameters[0]), result...)
		case "append":
			if len(step.Parameters) != 1 {
				return nil, errors.New("append needs exactly one parameter")
			}
			result = append(result, []byte(step.Parameters[0])...)
		case "random_mixed":
			random, err := randomOfLength(lettersMixed, step.Parameters)
			if err != nil {
				return nil, err
			}
			result = append(result, random...)
		case "random_number":
			random, err := randomOfLength(lettersNumber, step.Parameters)
			if err != nil {
				return nil, err
			}
			result = append(result, random...)
		case "random_alpha":
			random, err := randomOfLength(lettersAlpha, step.Parameters)
			if err != nil {
				return nil, err
			}
			result = append(result, random...)
		case "choose_random":
			if len(step.Parameters) == 0 {
				return nil, errors.New("choose_random needs at least one choice")
			}
			choice := step.Parameters[rand.Intn(len(step.Parameters))]
			result = append(result, []byte(choice)...)
		default:
			return nil, fmt.Errorf("unknown transformation: %s", step.Function)
		}
	}
	return result, nil
}

// ReverseTransforms takes a value back through the transformations of the
// configuration, the other way around.
func ReverseTransforms(data []byte, transforms []Transform) ([]byte, error) {
	result := data
	for index := len(transforms) - 1; index >= 0; index-- {
		step := transforms[index]
		switch strings.ToLower(step.Function) {
		case "base64":
			decoded, err := base64.StdEncoding.DecodeString(string(result))
			if err != nil {
				return nil, err
			}
			result = decoded
		case "prepend":
			if len(step.Parameters) != 1 {
				return nil, errors.New("prepend needs exactly one parameter")
			}
			if len(result) <= len(step.Parameters[0]) {
				return nil, errors.New("the value is too short to hold the prefix")
			}
			result = result[len(step.Parameters[0]):]
		case "append":
			if len(step.Parameters) != 1 {
				return nil, errors.New("append needs exactly one parameter")
			}
			if len(result) <= len(step.Parameters[0]) {
				return nil, errors.New("the value is too short to hold the suffix")
			}
			result = result[:len(result)-len(step.Parameters[0])]
		case "random_mixed", "random_number", "random_alpha":
			length, err := lengthOf(step.Parameters)
			if err != nil {
				return nil, err
			}
			if len(result) <= length {
				return nil, errors.New("the value is too short to hold the random part")
			}
			result = result[:len(result)-length]
		case "choose_random":
			if len(step.Parameters) == 0 {
				return nil, errors.New("choose_random needs at least one choice")
			}
			matched := ""
			for _, choice := range step.Parameters {
				if !strings.HasSuffix(string(result), choice) {
					continue
				}
				if len(choice) > len(matched) {
					matched = choice
				}
			}
			if matched == "" {
				return nil, errors.New("the value does not end with one of the choices")
			}
			result = result[:len(result)-len(matched)]
		default:
			return nil, fmt.Errorf("unknown transformation: %s", step.Function)
		}
	}
	return result, nil
}

func randomOfLength(letters string, parameters []string) ([]byte, error) {
	length, err := lengthOf(parameters)
	if err != nil {
		return nil, err
	}
	random := make([]byte, length)
	for index := range random {
		random[index] = letters[rand.Intn(len(letters))]
	}
	return random, nil
}

func lengthOf(parameters []string) (int, error) {
	if len(parameters) != 1 {
		return 0, errors.New("the transformation needs exactly one length")
	}
	length, err := strconv.Atoi(parameters[0])
	if err != nil {
		return 0, err
	}
	if length < 0 {
		return 0, errors.New("the length cannot be negative")
	}
	return length, nil
}
