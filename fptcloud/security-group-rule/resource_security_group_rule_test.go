package fptcloud_security_group_rule_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	common "terraform-provider-fptcloud/commons"
	"terraform-provider-fptcloud/fptcloud/security-group-rule"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
)

const ruleNotFoundReply = `{"status": false, "error_code": "1502008", "message": "Security group rule not found"}`

func clientReplying(t *testing.T, status int, reply string) *common.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(status)
		_, _ = rw.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)

	client, err := common.NewClientForTestingWithServer(server)
	assert.NoError(t, err)
	return client
}

func ruleState() *terraform.InstanceState {
	return &terraform.InstanceState{
		ID:         "rule-1",
		Attributes: map[string]string{"id": "rule-1", "vpc_id": "vpc-1", "security_group_id": "group-1"},
	}
}

func TestReadSecurityGroupRule_RemovesAMissingRuleFromState(t *testing.T) {
	client := clientReplying(t, http.StatusBadRequest, ruleNotFoundReply)

	state, diags := fptcloud_security_group_rule.ResourceSecurityGroupRule().
		RefreshWithoutUpgrade(context.Background(), ruleState(), client)

	assert.False(t, diags.HasError(), "%v", diags)
	assert.Nil(t, state)
}

func TestReadSecurityGroupRule_KeepsTheStateOnOtherErrors(t *testing.T) {
	cases := map[string]struct {
		status int
		reply  string
	}{
		"another 400":       {http.StatusBadRequest, `{"error_code": "1502021", "message": "Failed"}`},
		"400 without code":  {http.StatusBadRequest, `bad request`},
		"permission denied": {http.StatusForbidden, `{"error_code": "403", "message": "Forbidden"}`},
		"plain 404":         {http.StatusNotFound, `not found`},
		"server error":      {http.StatusBadGateway, `bad gateway`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := clientReplying(t, tc.status, tc.reply)

			state, diags := fptcloud_security_group_rule.ResourceSecurityGroupRule().
				RefreshWithoutUpgrade(context.Background(), ruleState(), client)

			assert.True(t, diags.HasError())
			assert.NotNil(t, state)
			assert.Equal(t, "rule-1", state.ID)
		})
	}
}

func TestReadSecurityGroupRule_MissingRuleIsAnErrorRightAfterCreate(t *testing.T) {
	client := clientReplying(t, http.StatusBadRequest, ruleNotFoundReply)
	r := fptcloud_security_group_rule.ResourceSecurityGroupRule()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"vpc_id": "vpc-1"})
	d.SetId("rule-1")
	assert.NoError(t, d.Set("id", "rule-1"))
	d.MarkNewResource()

	diags := r.ReadContext(context.Background(), d, client)

	assert.True(t, diags.HasError())
	assert.Equal(t, "rule-1", d.Id())
}

func TestDeleteSecurityGroupRule_AcceptsARuleThatIsAlreadyGone(t *testing.T) {
	client := clientReplying(t, http.StatusBadRequest, ruleNotFoundReply)

	_, err := fptcloud_security_group_rule.NewSecurityGroupRuleService(client).Delete("vpc-1", "rule-1")

	assert.NoError(t, err)
}

func TestDeleteSecurityGroupRule_ReturnsOtherErrors(t *testing.T) {
	client := clientReplying(t, http.StatusBadRequest, `{"error_code": "1502021", "message": "Failed"}`)

	_, err := fptcloud_security_group_rule.NewSecurityGroupRuleService(client).Delete("vpc-1", "rule-1")

	assert.ErrorContains(t, err, "1502021")
}
