package model

import "github.com/songquanpeng/one-api/common/config"

const (
	SingleUserId    = 1
	SingleTokenId   = 1
	SingleUserName  = "single-user"
	SingleTokenName = "api-token"
	SingleUserGroup = "default"
	SingleUserQuota = int64(1 << 60)
	SingleTokenSessionKey = "api_token"
)

func SingleTokenMode() bool {
	return config.GetAPIToken() != ""
}

func SingleUser() *User {
	return &User{
		Id:          SingleUserId,
		Username:    SingleUserName,
		DisplayName: SingleUserName,
		Role:        RoleRootUser,
		Status:      UserStatusEnabled,
	}
}
