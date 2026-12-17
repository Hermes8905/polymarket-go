// 翻译自 packages/client/src/validation.ts
package client

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const maxIssuesInMessage = 99

var identifierRegex = regexp.MustCompile(`^[$A-Z_a-z][$\w]*$`)

// ValidationIssue represents a single input or response validation failure.
type ValidationIssue struct {
	Code          string
	Message       string
	Path          []any
	UnionBranches [][]ValidationIssue
}

// ValidationError collects structured validation issues (Go analogue of ZodError).
type ValidationError struct {
	Issues []ValidationIssue
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	return FormatInputValidationError(e)
}

type formattedIssue struct {
	code    string
	message string
	hasPath bool
	path    string
}

// ResponseValidationContext carries endpoint diagnostics for response validation errors.
type ResponseValidationContext struct {
	Endpoint string
}

// FormatInputValidationError formats a ValidationError into an SDK-oriented input validation message.
func FormatInputValidationError(err *ValidationError) string {
	if err == nil {
		return "It was not possible to determine a more specific reason."
	}
	issues := flattenIssues(err.Issues)
	if len(issues) == 0 {
		return "It was not possible to determine a more specific reason."
	}
	return strings.Join([]string{
		"Fix the following issues:",
		formatIssues(issues),
	}, "\n")
}

// FormatResponseValidationError formats a ValidationError into an SDK-oriented response validation message.
func FormatResponseValidationError(err *ValidationError, ctx ResponseValidationContext) string {
	var issues []formattedIssue
	if err != nil {
		issues = flattenIssues(err.Issues)
	}
	if len(issues) == 0 {
		return strings.Join([]string{
			"Received an incompatible API response.",
			fmt.Sprintf("Endpoint: %s", ctx.Endpoint),
			"This usually means the API response shape changed in a breaking way or the SDK is outdated.",
			"It was not possible to determine a more specific reason.",
		}, "\n")
	}
	return strings.Join([]string{
		"Received an incompatible API response.",
		fmt.Sprintf("Endpoint: %s", ctx.Endpoint),
		"This usually means the API response shape changed in a breaking way or the SDK is outdated.",
		"Fix the following issues:",
		formatIssues(issues),
	}, "\n")
}

func formatIssues(issues []formattedIssue) string {
	lines := make([]string, len(issues))
	for i, issue := range issues {
		if !issue.hasPath {
			lines[i] = "- " + issue.message
		} else {
			lines[i] = "- " + issue.path + ": " + issue.message
		}
	}
	return strings.Join(lines, "\n")
}

func flattenIssues(issues []ValidationIssue) []formattedIssue {
	flattened := flattenIssueBranches(issues, nil)
	if len(flattened) > maxIssuesInMessage {
		return flattened[:maxIssuesInMessage]
	}
	return flattened
}

func flattenIssueBranches(issues []ValidationIssue, pathPrefix []any) []formattedIssue {
	var flattened []formattedIssue
	for _, issue := range issues {
		path := make([]any, 0, len(pathPrefix)+len(issue.Path))
		path = append(path, pathPrefix...)
		path = append(path, issue.Path...)

		if issue.Code == "invalid_union" {
			for _, branch := range issue.UnionBranches {
				flattened = append(flattened, flattenIssueBranches(branch, path)...)
			}
			continue
		}

		fi := formattedIssue{
			code:    issue.Code,
			message: issue.Message,
		}
		if len(path) > 0 {
			fi.hasPath = true
			fi.path = formatPath(path)
		}
		flattened = append(flattened, fi)
	}
	return dedupeIssues(flattened)
}

func dedupeIssues(issues []formattedIssue) []formattedIssue {
	seen := make(map[string]struct{}, len(issues))
	deduped := make([]formattedIssue, 0, len(issues))

	for _, issue := range issues {
		key := issue.code + ":" + issue.path + ":" + issue.message
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		deduped = append(deduped, issue)
	}

	sort.SliceStable(deduped, func(i, j int) bool {
		return compareIssues(deduped[i], deduped[j]) < 0
	})

	return deduped
}

func compareIssues(left, right formattedIssue) int {
	if !left.hasPath && right.hasPath {
		return -1
	}
	if left.hasPath && !right.hasPath {
		return 1
	}
	if left.path < right.path {
		return -1
	}
	if left.path > right.path {
		return 1
	}
	return 0
}

func formatPath(path []any) string {
	var b strings.Builder
	for _, segment := range path {
		switch s := segment.(type) {
		case int:
			b.WriteByte('[')
			b.WriteString(strconv.Itoa(s))
			b.WriteByte(']')
		case int64:
			b.WriteByte('[')
			b.WriteString(strconv.FormatInt(s, 10))
			b.WriteByte(']')
		case uint:
			b.WriteByte('[')
			b.WriteString(strconv.FormatUint(uint64(s), 10))
			b.WriteByte(']')
		case uint64:
			b.WriteByte('[')
			b.WriteString(strconv.FormatUint(s, 10))
			b.WriteByte(']')
		case string:
			if strings.Contains(s, `"`) {
				b.WriteString(`["`)
				b.WriteString(strings.ReplaceAll(s, `"`, `\"`))
				b.WriteString(`"]`)
			} else if !identifierRegex.MatchString(s) {
				b.WriteString(`["`)
				b.WriteString(s)
				b.WriteString(`"]`)
			} else if b.Len() == 0 {
				b.WriteString(s)
			} else {
				b.WriteByte('.')
				b.WriteString(s)
			}
		}
	}
	return b.String()
}
