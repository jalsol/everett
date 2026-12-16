//go:build !sim

package replay

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var repoPathParamPattern = regexp.MustCompile(`\{([^{}]+)\}`)

const (
	repoMaxHTTPOperations = 24
	repoMaxValueDepth     = 3
	repoMaxSliceLength    = 3
)

// generateRepoCase creates one bounded, seed-reproducible case for a target.
func generateRepoCase(target RepoTarget, campaignSeed uint64, attempt int, seed int64) RepoCaseData {
	rng := rand.New(rand.NewPCG(repoTargetSeed(campaignSeed, target.ID, attempt), uint64(seed+1)))
	base := RepoCaseData{Seed: seed}
	switch target.Origin {
	case RepoTest:
		base.Kind = "test"
		base.Test = target.Name
	case RepoComponent:
		base.Kind = "call"
		args := make([]json.RawMessage, 0, len(target.Params))
		for index, param := range target.Params {
			var value any
			if attempt == 0 {
				value = repoZeroValue(param.Type)
			} else {
				value = repoJSONValue(param.Type, rng, attempt+index, 0)
			}
			data, err := json.Marshal(value)
			if err != nil {
				data = []byte("null")
			}
			args = append(args, data)
		}
		base.Call = &RepoCallCase{Name: target.Name, Args: args}
	case RepoApplication:
		base.Kind = "http"
		base.HTTP = &RepoHTTPCase{Operations: generateRepoHTTPOperations(target, rng, attempt)}
	}
	return base
}

func repoTargetSeed(campaignSeed uint64, targetID string, attempt int) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(targetID))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write([]byte(fmt.Sprintf("%d:%d", campaignSeed, attempt)))
	return hash.Sum64()
}

func generateRepoHTTPOperations(target RepoTarget, rng *rand.Rand, variant int) []RepoOperation {
	var operations []RepoOperation
	nextGroup := 1
	for _, route := range target.Routes {
		method, path := route.Method, route.Path
		if method == "" {
			method = "GET"
		}
		createIndex := -1
		if method == "POST" && repoPathParamPattern.FindStringIndex(path) == nil {
			createIndex = len(operations)
		}
		primary := RepoOperation{
			Method: method, Path: repoSubstitutePath(path, rng, variant, 0),
			IDFrom: -1, ContentType: repoContentType(method, target.BodyFields),
		}
		if len(target.QueryKeys) > 0 && routeLikelyQueries(route, target.QueryKeys) {
			key := target.QueryKeys[(variant+rng.IntN(len(target.QueryKeys)))%len(target.QueryKeys)]
			primary.Query = repoQuery(key, repoQueryValue(rng, variant))
		}
		if methodNeedsBody(method) && len(target.BodyFields) > 0 {
			primary.Body = repoBodyJSON(target.BodyFields, rng, variant, false)
		}
		if primary.Path == "" {
			primary.Path = path
		}
		operations = append(operations, primary)
		if len(operations) >= repoMaxHTTPOperations {
			break
		}
		if len(target.QueryKeys) > 0 {
			for offset, key := range target.QueryKeys {
				if len(operations) >= repoMaxHTTPOperations {
					break
				}
				value := repoQueryValue(rng, variant+offset+1)
				if offset == 0 {
					value = ""
				}
				operations = append(operations, RepoOperation{
					Method: method, Path: primary.Path,
					Query: repoQuery(key, value), IDFrom: -1,
					ContentType: repoContentType(method, target.BodyFields),
				})
			}
		}
		if methodNeedsBody(method) {
			if len(operations) >= repoMaxHTTPOperations {
				break
			}
			operations = append(operations, RepoOperation{
				Method: method, Path: primary.Path, Body: "", IDFrom: -1,
				ContentType: "application/json", Note: "empty body",
			})
			if len(operations) < repoMaxHTTPOperations {
				operations = append(operations, RepoOperation{
					Method: method, Path: primary.Path, Body: "{", IDFrom: -1,
					ContentType: "application/json", Note: "malformed body",
				})
			}
		}
		if repoPathParamPattern.MatchString(path) {
			if len(operations) < repoMaxHTTPOperations {
				operations = append(operations, RepoOperation{
					Method: method, Path: repoSubstitutePath(path, rng, variant+1, 1),
					IDFrom: -1, ContentType: repoContentType(method, target.BodyFields),
					Note: "boundary path",
				})
			}
		}
		if createIndex >= 0 {
			for _, follow := range target.Routes {
				followMethod, followPath := follow.Method, follow.Path
				if followMethod != "GET" && followMethod != "DELETE" {
					continue
				}
				if !strings.HasPrefix(followPath, strings.TrimSuffix(path, "/")+"/{") {
					continue
				}
				if len(operations) >= repoMaxHTTPOperations {
					break
				}
				operations = append(operations, RepoOperation{
					Method: followMethod, Path: repoFollowPath(followPath, createIndex),
					Group: nextGroup, IDFrom: createIndex,
					ContentType: repoContentType(followMethod, nil),
					Note:        "uses id from create",
				})
			}
			nextGroup++
		}
	}
	if len(operations) > repoMaxHTTPOperations {
		operations = operations[:repoMaxHTTPOperations]
	}
	return operations
}

func routeLikelyQueries(route RepoRoute, keys []string) bool {
	if len(keys) == 0 {
		return false
	}
	return route.Handler == "" || strings.Contains(route.Handler, "Query")
}

func repoFollowPath(path string, createIndex int) string {
	token := fmt.Sprintf("$EVERETT_ID_%d", createIndex)
	return repoPathParamPattern.ReplaceAllStringFunc(path, func(match string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(match, "{"), "}")
		if inner == "$" {
			return match
		}
		return token
	})
}

func repoSubstitutePath(path string, rng *rand.Rand, variant, salt int) string {
	index := 0
	return repoPathParamPattern.ReplaceAllStringFunc(path, func(match string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(match, "{"), "}")
		if inner == "$" {
			return match
		}
		if strings.HasSuffix(inner, "...") {
			inner = strings.TrimSuffix(inner, "...")
		}
		value := repoPathValue(rng, variant+index+salt)
		index++
		return url.PathEscape(value)
	})
}

func repoPathValue(rng *rand.Rand, variant int) string {
	values := []string{"0", "1", "-1", "9223372036854775807", "-9223372036854775808", "abc"}
	if variant < 0 {
		variant = -variant
	}
	if variant%4 == 0 {
		return "0"
	}
	return values[(variant+rng.IntN(len(values)))%len(values)]
}

func repoQueryValue(rng *rand.Rand, variant int) string {
	values := []string{"", "0", "1", "-1", "abc", "9223372036854775807"}
	if variant < 0 {
		variant = -variant
	}
	if variant%3 == 0 {
		return ""
	}
	return values[(variant+rng.IntN(len(values)))%len(values)]
}

func repoQuery(key, value string) string {
	if value == "" {
		return url.QueryEscape(key) + "="
	}
	return url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

func repoContentType(method string, fields []RepoField) string {
	if methodNeedsBody(method) || len(fields) > 0 {
		return "application/json"
	}
	return ""
}

func methodNeedsBody(method string) bool {
	switch method {
	case "POST", "PUT", "PATCH":
		return true
	}
	return false
}

func repoBodyJSON(fields []RepoField, rng *rand.Rand, variant int, malformed bool) string {
	if malformed {
		return "{"
	}
	object := make(map[string]any, len(fields))
	for index, field := range fields {
		object[field.Name] = repoJSONValue(field.Type, rng, variant+index, 0)
	}
	data, err := json.Marshal(object)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func repoJSONValue(typ RepoType, rng *rand.Rand, variant, depth int) any {
	if depth > repoMaxValueDepth {
		return repoZeroValue(typ)
	}
	switch typ.Kind {
	case "bool":
		return variant%2 == 1
	case "string":
		values := []string{"", "a", "0", "1234567890", strings.Repeat("x", 64)}
		if variant%3 == 0 {
			return ""
		}
		return values[(variant+rng.IntN(len(values)))%len(values)]
	case "int":
		values := []int64{0, 1, -1, 2, maxIntForBits(typ.Bits), minIntForBits(typ.Bits)}
		if variant%4 == 0 {
			return 0
		}
		return values[(variant+rng.IntN(len(values)))%len(values)]
	case "uint":
		values := []uint64{0, 1, 2, maxUintForBits(typ.Bits)}
		if variant%4 == 0 {
			return 0
		}
		return values[(variant+rng.IntN(len(values)))%len(values)]
	case "float":
		values := []float64{0, 1, -1, 1.5, -1.5}
		if variant%4 == 0 {
			return 0.0
		}
		return values[(variant+rng.IntN(len(values)))%len(values)]
	case "bytes":
		length := (variant + rng.IntN(repoMaxSliceLength+1)) % (repoMaxSliceLength + 1)
		data := make([]byte, length)
		for index := range data {
			data[index] = byte(variant + index)
		}
		return base64.StdEncoding.EncodeToString(data)
	case "slice":
		length := (variant + rng.IntN(repoMaxSliceLength+1)) % (repoMaxSliceLength + 1)
		values := make([]any, 0, length)
		for index := 0; index < length; index++ {
			if typ.Elem == nil {
				break
			}
			values = append(values, repoJSONValue(*typ.Elem, rng, variant+index, depth+1))
		}
		return values
	case "pointer":
		if typ.Elem == nil || depth >= repoMaxValueDepth || variant%3 == 0 {
			return nil
		}
		return repoJSONValue(*typ.Elem, rng, variant, depth+1)
	case "struct":
		object := make(map[string]any, len(typ.Fields))
		for index, field := range typ.Fields {
			object[field.Name] = repoJSONValue(field.Type, rng, variant+index, depth+1)
		}
		return object
	}
	return nil
}

func repoZeroValue(typ RepoType) any {
	switch typ.Kind {
	case "bool":
		return false
	case "string":
		return ""
	case "int", "uint", "float":
		return 0
	case "bytes":
		return ""
	case "slice":
		return []any{}
	case "pointer":
		return nil
	case "struct":
		object := make(map[string]any, len(typ.Fields))
		for _, field := range typ.Fields {
			object[field.Name] = repoZeroValue(field.Type)
		}
		return object
	}
	return nil
}

func maxIntForBits(bits int) int64 {
	switch bits {
	case 8:
		return 127
	case 16:
		return 32767
	case 32:
		return 2147483647
	default:
		return 9223372036854775807
	}
}

func minIntForBits(bits int) int64 {
	switch bits {
	case 8:
		return -128
	case 16:
		return -32768
	case 32:
		return -2147483648
	default:
		return -9223372036854775808
	}
}

func maxUintForBits(bits int) uint64 {
	switch bits {
	case 8:
		return 255
	case 16:
		return 65535
	case 32:
		return 4294967295
	default:
		return 18446744073709551615
	}
}

// mutateRepoCase changes one bounded value from a previously useful case.
func mutateRepoCase(input RepoCaseData, rng *rand.Rand, target RepoTarget) RepoCaseData {
	output := input
	switch input.Kind {
	case "http":
		if input.HTTP == nil {
			return output
		}
		operations := append([]RepoOperation(nil), input.HTTP.Operations...)
		if len(operations) == 0 {
			return output
		}
		index := rng.IntN(len(operations))
		operation := operations[index]
		switch rng.IntN(3) {
		case 0:
			if operation.IDFrom < 0 && !strings.Contains(operation.Path, "$EVERETT_ID_") {
				operation.Path = repoSubstitutePath(operation.Path, rng, rng.IntN(6), rng.IntN(6))
			}
		case 1:
			if operation.IDFrom < 0 {
				if key := target.QueryKeys; len(key) > 0 && rng.IntN(2) == 0 {
					operation.Query = repoQuery(key[rng.IntN(len(key))], repoQueryValue(rng, rng.IntN(6)))
				} else {
					operation.Body = repoBodyJSON(target.BodyFields, rng, rng.IntN(6), rng.IntN(4) == 0)
				}
			}
		case 2:
			if operation.IDFrom < 0 {
				operation.Body = repoBodyJSON(target.BodyFields, rng, rng.IntN(6), rng.IntN(3) == 0)
			}
		}
		operations[index] = operation
		output.HTTP = &RepoHTTPCase{Operations: operations}
	case "call":
		if input.Call == nil || len(target.Params) == 0 {
			return output
		}
		call := *input.Call
		args := append([]json.RawMessage(nil), call.Args...)
		index := rng.IntN(len(target.Params))
		value := repoJSONValue(target.Params[index].Type, rng, rng.IntN(6), 0)
		data, err := json.Marshal(value)
		if err != nil {
			return output
		}
		if index < len(args) {
			args[index] = data
		}
		call.Args = args
		output.Call = &call
	}
	return output
}

func repoCaseDigest(input RepoCaseData) string {
	data, _ := json.Marshal(input)
	hash := fnv.New64a()
	_, _ = hash.Write(data)
	return fmt.Sprintf("%x", hash.Sum64())
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
