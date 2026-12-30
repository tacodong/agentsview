package server

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditDiffFileHistory(t *testing.T) {
	patch := "*** Begin Patch\n*** Update File: a\n+only a\n*** Update File: b\n+only b\n*** End Patch"
	assert.Equal(t, "*** Update File: b\n+only b", EditDiff("apply_patch", patch, "b", true))
	data, err := json.Marshal(map[string]string{"patch": patch})
	require.NoError(t, err)
	assert.Equal(t, "*** Update File: a\n+only a", EditDiff("Edit", string(data), "a", true))
	secret := "AKIA7QHWN2DKR4FYPLJM"
	input, err := json.Marshal(map[string]string{"old_string": secret, "new_string": "new"})
	require.NoError(t, err)
	rendered := EditDiff("Edit", string(input), "a", true)
	assert.NotContains(t, rendered, secret)
	assert.Contains(t, rendered, "AKIA…PLJM")
}

func TestEditDiffRedactsPrivateKeys(t *testing.T) {
	const keyBody = "b7Qx2LmZp9RtVw4KcYs8HdNf3GjUa6EeTk1XoBi5PvCzMqWrSl0DyFhJgAnOuItR\n" +
		"Zk4TnWv8QyXc2JbLh7MsPd5FgRa9EoUi3KtVx6BzNqCw1YmHjSl0DfGpAeIrOuTq"
	oldKey := "-----BEGIN RSA PRIVATE KEY-----\n" + keyBody + "\n-----END RSA PRIVATE KEY-----"
	newKey := "-----BEGIN PRIVATE KEY-----\n" + strings.ToLower(keyBody) + "\n-----END PRIVATE KEY-----"
	prefix := func(marker, text string) string {
		return marker + strings.ReplaceAll(text, "\n", "\n"+marker)
	}
	const masked = "[redacted private key block]"
	patchHeader := "*** Begin Patch\n*** Update File: a\n@@\n"

	tests := []struct {
		name  string
		input map[string]string
		want  string
	}{
		{
			"removed from edit text",
			map[string]string{"old_string": "a=1\n" + oldKey + "\nb=2", "new_string": "a=1\nb=2"},
			"@@ -1,6 +1,2 @@\n-a=1\n-" + masked + "\n-b=2\n+a=1\n+b=2",
		},
		{
			"replaced in edit text",
			map[string]string{"old_string": oldKey, "new_string": newKey},
			"@@ -1,4 +1,4 @@\n-" + masked + "\n+" + masked,
		},
		{
			"removed in stored diff",
			map[string]string{"diff": "@@ -1,5 +1 @@\n keep\n" + prefix("-", oldKey)},
			"@@ -1,5 +1 @@\n keep\n-" + masked,
		},
		{
			"unchanged context in stored diff",
			map[string]string{"diff": "@@ -1,5 +1,5 @@\n" + prefix(" ", oldKey) + "\n-old\n+new"},
			"@@ -1,5 +1,5 @@\n " + masked + "\n-old\n+new",
		},
		{
			"removed in patch",
			map[string]string{"patch": patchHeader + prefix("-", oldKey) + "\n+new\n*** End Patch"},
			"*** Update File: a\n@@\n-" + masked + "\n+new",
		},
		{
			"body replaced between shared marker lines",
			map[string]string{"diff": " -----BEGIN PRIVATE KEY-----\n" + prefix("-", keyBody) + "\n" +
				prefix("+", strings.ToLower(keyBody)) + "\n -----END PRIVATE KEY-----\n tail"},
			" " + masked + "\n tail",
		},
		{
			"ordinary edit is unchanged",
			map[string]string{"diff": "@@ -1,2 +1,2 @@\n-first\n+second\n kept"},
			"@@ -1,2 +1,2 @@\n-first\n+second\n kept",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := json.Marshal(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, EditDiff("Edit", string(input), "a", true))
		})
	}
}
