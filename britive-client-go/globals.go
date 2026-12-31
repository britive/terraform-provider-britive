package britive

import (
	"errors"
)

const (
	defaultMaxRetries                = 10
	emptyString                      = ""
	tagLockName                      = "tag"
	profileLockName                  = "profile"
	permissionLockName               = "permissions"
	roleLockName                     = "role"
	policyLockName                   = "policy"
	accountId                        = "accountId"
	environmentId                    = "environmentId"
	constraintLockName               = "constraint"
	applicationLockName              = "application"
	advancedSettingLockName          = "advancedSetting"
	environment                      = "Environment"
	environmentGroup                 = "EnvironmentGroup"
	resourceTypeLockName             = "resourceType"
	responseTemplateLockName         = "responseTemplate"
	resourceTypePermissions          = "resourceTypePermissions"
	rotationTemplateLockName         = "rotationTemplate"
	scanSettingsLockName             = "scanSettings"
	scheduleScanLockName             = "scheduleScan"
	applicationScanScheduleLockName  = "applicationScanSchedule"
	resourceLabelLockName            = "resourceLabel"
	resourceManagerProfileLock       = "resourceManagerProfile"
	resourceManagerProfilePolicyLock = "resourceManagerProfilePolicy"
	resourceManagerProfilePermission = "resourceManagerProfilePermission"
	serverAccessLockName             = "serverAccess"
	resourceManagerResourcePolicy    = "resourceManagerResourcePolicy"
	brokerPoolLockName               = "brokerPool"
	permissionLabelLockName          = "permissionLabel"
	securityPolicyLockName           = "securityPolicy"
)

var (
	//ErrNotFound - godoc
	ErrNotFound     = errors.New("could not find")
	ErrNoContent    = errors.New("no content")
	ErrNotSupported = errors.New("not supported")
)
