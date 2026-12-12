package admin

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupRequestsAGYCLIOnly(t *testing.T) {
	var create CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"name":"agy","platform":"gemini","agy_cli_only":true}`), &create))
	require.True(t, create.AGYCLIOnly)

	var update UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"agy_cli_only":false}`), &update))
	require.NotNil(t, update.AGYCLIOnly)
	require.False(t, *update.AGYCLIOnly)
	var omitted UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.Nil(t, omitted.AGYCLIOnly)

	for _, enabled := range []bool{true, false} {
		group := &service.Group{Platform: service.PlatformGemini, AGYCLIOnly: enabled}
		body, err := json.Marshal(dto.GroupFromServiceAdmin(group))
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(body, &fields))
		require.Equal(t, enabled, fields["agy_cli_only"])
	}
}
