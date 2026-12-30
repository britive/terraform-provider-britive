package britive

// Config - godoc
type Config struct {
	Tenant string `json:"tenant"`
	Token  string `json:"token"`
}

// HTTPErrorResponse - godoc
type HTTPErrorResponse struct {
	Status    int64       `json:"status"`
	Message   string      `json:"message"`
	ErrorCode string      `json:"errorCode"`
	Details   interface{} `json:"details"`
}

// Tag - godoc
type Tag struct {
	ID                       string                    `json:"userTagId,omitempty"`
	Name                     string                    `json:"name"`
	Description              string                    `json:"description"`
	Status                   string                    `json:"status,omitempty"`
	UserTagIdentityProviders []UserTagIdentityProvider `json:"userTagIdentityProviders,omitempty"`
	External                 bool                      `json:"external,omitempty"`
	Requestable              bool                      `json:"requestable,omitempty"`
	Attributes               []TagAttribute            `json:"attributes,omitempty"`
}

// TagAttribute - godoc
type TagAttribute struct {
	AttributeName  string `json:"attributeName"`
	AttributeValue string `json:"attributeValue"`
	AttributeID    string `json:"attributeId,omitempty"`
}

// TagAttributesUpdateRequest - Request body for PATCH /user-tags (attributes + requestable update)
type TagAttributesUpdateRequest struct {
	UserTagID   string         `json:"userTagId"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Requestable *bool          `json:"requestable,omitempty"`
	Attributes  []TagAttribute `json:"attributes"`
}

// UserTagIdentityProvider - godoc
type UserTagIdentityProvider struct {
	IdentityProvider IdentityProvider `json:"identityProvider"`
	ExternalID       interface{}      `json:"externalId,omitempty"`
}

// IdentityProvider - godoc
type IdentityProvider struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	// AllowEditingExternalTags mirrors the identity provider's SCIM setting
	// "Allow tag name and description to be editable". When false, the API
	// rejects name/description changes on connected external tags (UT-0010).
	AllowEditingExternalTags bool `json:"allowEditingExternalTags,omitempty"`
}

// User - godoc
type User struct {
	AdminRoles       []AdminRole      `json:"adminRoles,omitempty"`
	Type             string           `json:"type,omitempty"`
	Email            string           `json:"email,omitempty"`
	Username         string           `json:"username,omitempty"`
	FirstName        string           `json:"firstName,omitempty"`
	LastName         string           `json:"lastName,omitempty"`
	Name             string           `json:"name,omitempty"`
	ExternalID       interface{}      `json:"externalId,omitempty"`
	Mobile           interface{}      `json:"mobile,omitempty"`
	IdentityProvider IdentityProvider `json:"identityProvider,omitempty"`
	MappedAccounts   []interface{}    `json:"mappedAccounts,omitempty"`
	External         bool             `json:"external,omitempty"`
	Status           string           `json:"status,omitempty"`
	UserID           string           `json:"userId,omitempty"`
}

// AdminRole - godoc
type AdminRole struct {
	Name        string `json:"name,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
}

// Profile - godoc
type Profile struct {
	ProfileID                     string               `json:"papId,omitempty"`
	AppContainerID                string               `json:"appContainerId"`
	Name                          string               `json:"name"`
	Description                   string               `json:"description"`
	Status                        string               `json:"status,omitempty"`
	Associations                  []ProfileAssociation `json:"scope,omitempty"`
	ExpirationDuration            int64                `json:"expirationDuration,omitempty"`
	Extendable                    bool                 `json:"extendable"`
	NotificationPriorToExpiration *int64               `json:"notificationPriorToExpiration,omitempty"`
	ExtensionDuration             *int64               `json:"extensionDuration,omitempty"`
	ExtensionLimit                interface{}          `json:"extensionLimit,omitempty"`
	DestinationUrl                string               `json:"destinationUrl,omitempty"`
	PolicyOrderingEnabled         bool                 `json:"policyOrderingEnabled,omitempty"`
	// DelegationEnabled must NOT use omitempty: Go omits false for bool with omitempty,
	// which would prevent the PATCH from ever setting delegation to false.
	DelegationEnabled bool `json:"delegationEnabled"`
}

// Application - godoc
type Application struct {
	AppContainerID        string `json:"appContainerId"`
	CatalogAppDisplayName string `json:"catalogAppDisplayName,omitempty"`
}

// Application Environment - godoc
type ApplicationEnvironment struct {
	EnvironmentID   string `json:"id"`
	EnvironmentName string `json:"name"`
	EnvironmentType string `json:"type"`
}

// ProfilePermission - godoc
type ProfilePermission struct {
	ProfileID   string      `json:"papId,omitempty"`
	Name        string      `json:"name"`
	Type        string      `json:"type"`
	Description interface{} `json:"description,omitempty"`
	CheckStatus string      `json:"checkStatus,omitempty"`
	Message     string      `json:"message,omitempty"`
}

// ProfilePermissionRequest - godoc
type ProfilePermissionRequest struct {
	Operation  string            `json:"op"`
	Permission ProfilePermission `json:"permission"`
}

// Condition Constraint - godoc
type ConditionConstraint struct {
	Title       string `json:"title"`
	Expression  string `json:"expression"`
	Description string `json:"description"`
}

// Condition Constraint Result - godoc
type ConditionConstraintResult struct {
	Result []ConditionConstraint `json:"result"`
}

// Constraint - godoc
type Constraint struct {
	Name string `json:"name"`
}

// Constraint Result - godoc
type ConstraintResult struct {
	Result []Constraint `json:"result"`
}

// ApplicationRootEnvironmentGroup - godoc
type ApplicationRootEnvironmentGroup struct {
	EnvironmentGroups []Association `json:"environmentGroups,omitempty"`
	Environments      []Association `json:"environments,omitempty"`
}

// Association - godoc
type Association struct {
	ID               string      `json:"id,omitempty"`
	Name             string      `json:"name"`
	Description      interface{} `json:"description,omitempty"`
	ParentID         string      `json:"parentId,omitempty"`
	ParentGroupID    string      `json:"parentGroupId,omitempty"`
	InternalParentID string      `json:"internalParentId,omitempty"`
	Type             string      `json:"type,omitempty"`
	Status           string      `json:"status,omitempty"`
}

// ProfileAssociation - godoc
type ProfileAssociation struct {
	ProfileAssociationID interface{} `json:"papScopeId,omitempty"`
	Type                 string      `json:"type"`
	AppContainerID       interface{} `json:"appContainerId,omitempty"`
	Value                string      `json:"value"`
	ProfileID            string      `json:"papId,omitempty"`
}

// ProfileAssociationResource - godoc
type ProfileAssociationResource struct {
	ID          int64       `json:"id,omitempty"`
	Name        string      `json:"name"`
	Description interface{} `json:"description,omitempty"`
	NativeID    string      `json:"nativeId,omitempty"`
	ParentID    string      `json:"parentId,omitempty"`
	ParentName  string      `json:"parentName,omitempty"`
	Type        string      `json:"type,omitempty"`
}

// ApplicationType - godoc
type ApplicationType struct {
	ApplicationType string `json:"catalogAppName,omitempty"`
}

// EnvAccId - godoc
type EnvAccId struct {
	AccountId     string `json:"accountId,omitempty"`
	EnvironmentId string `json:"environmentId,omitempty"`
}

// ProfilePolicy - godoc
type ProfilePolicy struct {
	ProfileID    string                     `json:"papId,omitempty"`
	PolicyID     string                     `json:"id,omitempty"`
	Name         string                     `json:"name,omitempty"`
	Description  string                     `json:"description"`
	Condition    string                     `json:"condition"`
	Members      interface{}                `json:"members"`
	Consumer     string                     `json:"consumer"`
	AccessType   string                     `json:"accessType"`
	IsActive     bool                       `json:"isActive"`
	IsDraft      bool                       `json:"isDraft"`
	IsReadOnly   bool                       `json:"isReadOnly"`
	Associations []ProfilePolicyAssociation `json:"scopes"`
	ScopeTags    []ScopeTag                 `json:"scopeTags,omitempty"`
	Order        int                        `json:"order,omitempty"`
}

type ProfilePolicyAssociation struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ScopeTag - represents a tag-based scope filter
type ScopeTag struct {
	TagKey    string   `json:"tagKey"`
	TagValues []string `json:"tagValues"`
}

type ProfileSummary struct {
	AppContainerID                string `json:"appContainerId,omitempty"`
	PapId                         string `json:"papId,omitempty"`
	Name                          string `json:"name"`
	Description                   string `json:"description"`
	DestinationUrl                string `json:"destinationUrl,omitempty"`
	ExpirationDuration            int    `json:"expirationDuration,omitempty"`
	ExtensionDuration             int    `json:"extensionDuration,omitempty"`
	Extendable                    bool   `json:"extendable"`
	ExtensionLimit                int    `json:"extensionLimit,omitempty"`
	NotificationPriorToExpiration int    `json:"notificationPriorToExpiration"`
	PolicyOrderingEnabled         bool   `json:"policyOrderingEnabled"`
	UseDefaultAppUrl              bool   `json:"useDefaultAppUrl,omitempty"`
}

type ProfilePolicyPriority struct {
	ProfileID             string `json:"papId"`
	PolicyOrderingEnabled bool   `json:"policyOrderingEnabled"`
	PolicyOrder           []PolicyOrder
}

type PolicyOrder struct {
	Id    string `json:"id"`
	Order int    `json:"order"`
}

// PaginationResponse - godoc
type PaginationResponse struct {
	Count  int           `json:"count"`
	Page   int           `json:"page"`
	Size   int           `json:"size"`
	Sort   string        `json:"sort,omitempty"`
	Filter string        `json:"filter,omitempty"`
	Data   []interface{} `json:"data"`
}

// UserAttribute - godoc
type UserAttribute struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DataType    string `json:"dataType"`
	MultiValued bool   `json:"multiValued"`
	BuiltIn     bool   `json:"builtIn"`
	// IdentityTypes lists the identity types that can use the attribute, for example User,
	// ServiceIdentity or Tag. Empty when Britive does not return it.
	IdentityTypes []string `json:"identityTypes,omitempty"`
}

// SessionAttribute - godoc
type SessionAttribute struct {
	AttributeSchemaID    string `json:"attributeSchemaId"`
	MappingName          string `json:"mappingName"`
	Transitive           bool   `json:"transitive"`
	SessionAttributeType string `json:"sessionAttributeType"`
	AttributeValue       string `json:"attributeValue"`
	ID                   string `json:"id,omitempty"`
}

// Profile Additional Settings - godoc
type ProfileAdditionalSettings struct {
	ProfileID                    string `json:"papId"`
	UseApplicationCredentialType bool   `json:"useApplicationCredentialType"`
	ConsoleAccess                bool   `json:"consoleAccess"`
	ProgrammaticAccess           bool   `json:"programmaticAccess"`
	ProjectIdForServiceAccount   string `json:"projectIdForServiceAccount"`
}

// Permission - godoc
type Permission struct {
	PermissionID     string        `json:"id,omitempty"`
	Name             string        `json:"name"`
	Description      *string       `json:"description"`
	Consumer         string        `json:"consumer"`
	Resources        []interface{} `json:"resources"`
	Actions          []interface{} `json:"actions"`
	PermissionScopes []interface{} `json:"permissionScopes"`
}

// Resource - godoc
type Role struct {
	RoleID      string      `json:"id,omitempty"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Permissions interface{} `json:"permissions"`
}

// Policy - godoc
type Policy struct {
	PolicyID    string      `json:"id,omitempty"`
	Name        string      `json:"name,omitempty"`
	Description string      `json:"description"`
	Condition   string      `json:"condition"`
	Members     interface{} `json:"members"`
	Roles       interface{} `json:"roles"`
	Permissions interface{} `json:"permissions"`
	AccessType  string      `json:"accessType"`
	IsActive    bool        `json:"isActive"`
	IsDraft     bool        `json:"isDraft"`
	IsReadOnly  bool        `json:"isReadOnly"`
}

type ApplicationRequest struct {
	CatalogAppId          int    `json:"catalogAppId"`
	CatalogAppDisplayName string `json:"catalogAppDisplayName"`
}

type ApplicationResponse struct {
	AppContainerId        string                           `json:"appContainerId"`
	CatalogAppId          int                              `json:"catalogAppId"`
	CatalogAppDisplayName string                           `json:"catalogAppDisplayName"`
	CatalogAppName        string                           `json:"catalogAppName"`
	UserAccountMappings   []interface{}                    `json:"userAccountMappings,omitempty"`
	Properties            Properties                       `json:"catalogApplication,omitempty"`
	RootEnvironmentGroup  *ApplicationRootEnvironmentGroup `json:"rootEnvironmentGroup,omitempty"`
}

// Properties - despite the name, this is the application's catalog metadata (unmarshaled
// from the response's "catalogApplication" object - see ApplicationResponse.Properties),
// not just its configured property values. RequiresHierarchicalModel and
// SupportsEnvironmentScanning are used to derive whether org_scan/associations are supported
// for britive_application_scan_schedule - see
// resources.applicationScanScheduleCapabilitiesFromFlags. Confirmed present (both fields, at
// this same top level of catalogApplication) in a live GET /apps/{id}?view=minimized capture -
// the exact call GetApplication makes - so the minimized view does carry these flags, not just
// the full view.
type Properties struct {
	PropertyTypes               []PropertyTypes `json:"propertyTypes"`
	Version                     string          `json:"version"`
	RequiresHierarchicalModel   bool            `json:"requiresHierarchicalModel"`
	SupportsEnvironmentScanning bool            `json:"supportsEnvironmentScanning"`
}

type PropertyTypes struct {
	Name  string      `json:"name"`
	Value interface{} `json:"value"`
	Type  string      `json:"type,omitempty"`
}

type UserMappings struct {
	UserAccountMappings []UserMapping `json:"userAccountMappings"`
}

type UserMapping struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Application Entity Environment - godoc
type ApplicationEntityEnvironment struct {
	EntityID      string `json:"id,omitempty"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	ParentGroupID string `json:"parentGroupId"`
}

// Application Entity Group - godoc
type ApplicationEntityGroup struct {
	EntityID    string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ParentID    string `json:"parentId"`
}

// Advanced Settings - godoc
type AdvancedSettings struct {
	Settings []Setting `json:"settings"`
}

type Setting struct {
	SettingsType            string               `json:"settingsType"`
	ID                      string               `json:"id"`
	EntityID                string               `json:"entityId"`
	EntityType              string               `json:"entityType"`
	IsInherited             *bool                `json:"isInherited"`
	IsJustificationRequired *bool                `json:"isJustificationRequired,omitempty"`
	JustificationRegex      string               `json:"justificationRegex,omitempty"`
	ConnectionID            string               `json:"connectionId,omitempty"`
	ConnectionType          string               `json:"connectionType,omitempty"`
	IsITSMEnabled           *bool                `json:"isITSMEnabled,omitempty"`
	ItsmFilterCriterias     []ItsmFilterCriteria `json:"itsmFilterCriteria,omitempty"`
	IsAutoApprovalEnabled   *bool                `json:"isAutoApprovalEnabled,omitempty"`
	EscalationPolicies      []string             `json:"escalationPolicies,omitempty"`
}

type ItsmFilterCriteria struct {
	SupportedTicketType string                 `json:"supportedTicketType,omitempty"`
	Filter              map[string]interface{} `json:"filter,omitempty"`
}

// Connections
type Connection struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Type     string `json:"type,omitempty"`
	AuthType string `json:"authType,omitempty"`
}

// EscalationPolicies
type EscalationPolicies struct {
	Policies []map[string]string `json:"escalationPolicies,omitempty"`
	Count    int                 `json:"count,omitempty"`
	Page     int                 `json:"page,omitempty"`
	Size     int                 `json:"size,omitempty"`
	More     bool                `json:"more,omitempty"`
}

// ResourceType - godoc
// TaskServiceID: the backend now registers the resource type's scan task service
// automatically on create and returns its ID in that same 201 response (and deletes it
// automatically when the resource type is deleted) - no separate bootstrap/cleanup call
// needed. See resource_manager_resource_type_schedule_scan.go's doc comment for the
// task service's own lifecycle.
// IsRotationEnabled is a *bool (not bool) so the provider can distinguish "not part of this
// request" (nil, omitted from JSON) from an explicit "false" - the same field is sent on
// every create/update call alongside name/description, so a plain bool with `omitempty`
// would make it impossible to ever explicitly request false (Go omits a false bool with
// omitempty), and without omitempty a zero-value bool would be sent as false on every
// update that doesn't care about rotation at all, silently disabling it.
type ResourceType struct {
	ResourceTypeID    string      `json:"resourceTypeId,omitempty"`
	Name              string      `json:"name"`
	Description       string      `json:"description,omitempty"`
	Parameters        []Parameter `json:"parameters,omitempty"`
	TaskServiceID     string      `json:"taskServiceId,omitempty"`
	IsRotationEnabled *bool       `json:"isRotationEnabled,omitempty"`
}

type Parameter struct {
	ParamName   string `json:"name"`
	ParamType   string `json:"paramType"`
	IsMandatory bool   `json:"isMandatory"`
}

type ResponseTemplate struct {
	TemplateID             string `json:"templateId,omitempty"`
	Name                   string `json:"name"`
	Description            string `json:"description,omitempty"`
	IsConsoleAccessEnabled bool   `json:"isConsoleAccessEnabled"`
	ShowOnUI               bool   `json:"show_on_ui"`
	TemplateData           string `json:"template_data"`
}

type AllResponseTemplates struct {
	Count             int                `json:"count,omitempty"`
	ResponseTemplates []ResponseTemplate `json:"data,omitempty"`
}

// RotationTemplateCreateRequest - request body for creating a rotation template stub.
// The mode (local/inline-code/file), time limit, and variables are configured afterwards
// via UpdateRotationTemplate; the create call only accepts name/description.
type RotationTemplateCreateRequest struct {
	Name        string `json:"rotationTemplateName"`
	Description string `json:"rotationTemplateDesc,omitempty"`
}

// RotationTemplateSummary - shape returned by rotation template creation (a thinner shape
// than RotationTemplate's detail/update representation - e.g. "templateId"/"templateName"
// instead of "id"/"rotationTemplateName"). The same thinner shape is also returned by the
// paginated rotation-templates list endpoint, but only TemplateID is used today (the
// resource immediately follows up with a full GetRotationTemplate read-back) - the other
// fields the create/list response carries (templateName, description, createdOn, createdBy)
// aren't modeled here since nothing reads them; add them back if a list data source is
// ever built against that endpoint.
type RotationTemplateSummary struct {
	TemplateID string `json:"templateId,omitempty"`
}

// RotationTemplateVariable - a single variable exposed to a rotation template's script.
type RotationTemplateVariable struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	MultiValued bool   `json:"multivalued"`
}

// RotationTemplate - full detail of a rotation template, and the request/response shape
// for the metadata update call. Note: rotationTemplateName/rotationTemplateDesc are never
// accepted by the update call (confirmed by capture - present on GET, absent from every PUT
// body observed), so callers building an update payload must leave Name/Description unset.
// The API also returns id/resourceTypeId/resourceType/createdOn/createdBy/updatedOn/updatedBy,
// but none of them are read anywhere: the template's own ID is already tracked via
// RotationTemplateSummary.TemplateID at creation, and the rest are unused audit/parent
// metadata, so they're deliberately left out rather than kept as unread struct fields.
type RotationTemplate struct {
	Name         string                     `json:"rotationTemplateName,omitempty"`
	Description  string                     `json:"rotationTemplateDesc,omitempty"`
	TimeoutLimit int                        `json:"timeoutLimit"`
	IsLocal      bool                       `json:"isLocal"`
	InlineFile   bool                       `json:"inlineFile"`
	EditorType   string                     `json:"editorType,omitempty"`
	ScriptName   string                     `json:"scriptName,omitempty"`
	Variables    []RotationTemplateVariable `json:"variables"`
	PresignedURL string                     `json:"presignedUrl,omitempty"`
}

// PresignedURLResponse - response body of a presigned-url endpoint (shared shape between
// rotation templates' and scan settings' presigned-url endpoints).
type PresignedURLResponse struct {
	PresignedURL string `json:"presignedUrl"`
}

// ScanSettings - a resource type's scan settings. Unlike RotationTemplate, this is a
// singleton per resource type (no name/description, created via an idempotent PUT rather
// than POST-then-PUT) - see resource_manager_resource_type_scan_settings.go's doc comment.
// ScriptName intentionally has no `omitempty`: confirmed by capture that the API honors an
// explicit "" (clearing a previously-set script name on switching to Local), unlike
// RotationTemplate where the field is only ever added, never explicitly cleared.
// The API also returns resourceTypeId/createdOn/createdBy/updatedOn/updatedBy, but nothing
// reads them - resource_type_id is already known from the Terraform config that identifies
// this singleton, and the rest are unused audit metadata - so they're left out rather than
// kept as unread struct fields. ID is kept: it's used as an empty/non-empty sentinel to
// distinguish "never configured" from a real record.
type ScanSettings struct {
	ID           string `json:"id,omitempty"`
	ScriptName   string `json:"scriptName"`
	TimeoutLimit int    `json:"timeoutLimit"`
	IsLocal      bool   `json:"isLocal"`
	InlineFile   bool   `json:"inlineFile"`
	EditorType   string `json:"editorType,omitempty"`
	PresignedURL string `json:"presignedUrl,omitempty"`
}

// ScheduleScanTaskService - a resource type's scan task-service record. As of a recent API
// update, this is registered automatically when the resource type itself is created
// (britive.ResourceType.TaskServiceID) and deleted automatically when the resource type is
// deleted - GetScheduleScanTaskService is expected to always succeed for any resource type
// this provider manages, rather than the old "bundle a task in the same call to lazily
// create the service" flow.
type ScheduleScanTaskService struct {
	TaskServiceID   string `json:"taskServiceId,omitempty"`
	Name            string `json:"name,omitempty"`
	TenantNamespace string `json:"tenantNamespace,omitempty"`
	AppID           string `json:"appId,omitempty"`
	ScanSourceType  string `json:"scanSourceType,omitempty"`
	Enabled         bool   `json:"enabled"`
	QueueID         string `json:"queueId,omitempty"`
	TaskType        string `json:"taskType,omitempty"`
}

// ScheduleScanTask - the create/update request shape for a single scheduled scan ("task")
// under a resource type's scan task-service. FrequencyInterval has no `omitempty`: an
// explicit `null` must be sent for Daily (confirmed by capture), so a nil pointer here is
// meaningful and must be marshaled as JSON null, not omitted. Properties has no `omitempty`
// either: an explicit `{}` clears all resource label filters (confirmed by capture) - a nil
// map would marshal as JSON null instead, which the API would treat as "no change". Sent
// directly as the create call's body now (no taskService wrapper) - the backend rejects a
// bundled taskService+task create with 400.
type ScheduleScanTask struct {
	Name              string              `json:"name"`
	Description       string              `json:"description"`
	Properties        map[string][]string `json:"properties"`
	FrequencyType     string              `json:"frequencyType"`
	FrequencyInterval *int                `json:"frequencyInterval"`
	StartTime         string              `json:"startTime"`
}

// ScheduleScanTaskDetail - the response/list shape for a scheduled scan task. StartTime
// here is an [hour, minute] pair, unlike the "HH:MM" string ScheduleScanTask sends on
// write. The API also returns createdBy/created/modified/modifiedBy, but this resource
// doesn't expose them in Terraform state (see resource_type_schedule_scan_resource.go),
// so they're deliberately left out here too rather than kept as unread struct fields.
type ScheduleScanTaskDetail struct {
	TaskID            string              `json:"taskId,omitempty"`
	TaskServiceID     string              `json:"taskServiceId,omitempty"`
	TenantNamespace   string              `json:"tenantNamespace,omitempty"`
	Name              string              `json:"name"`
	Description       string              `json:"description"`
	Properties        map[string][]string `json:"properties"`
	StartTime         []int               `json:"startTime"`
	FrequencyType     string              `json:"frequencyType"`
	FrequencyInterval *int                `json:"frequencyInterval"`
	NextRun           int64               `json:"nextRun,omitempty"`
}

// ApplicationScanScope - a single scope entry ({type, value}) restricting an application scan
// schedule task to a specific Environment or EnvironmentGroup. Ignored by the API when the
// task's OrgScan is true.
type ApplicationScanScope struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ApplicationScanScheduleProperties - the properties payload for an application scan
// schedule task (confirmed by capture: {appId, scope, orgScan}). Scope is named to match the
// API's own wire field ("scope") deliberately, even though the Terraform-facing
// britive_application_scan_schedule resource calls the equivalent argument "associations" (to
// match the terminology britive_profile/britive_profile_policy already use for
// environment/environment-group assignment) - see
// resources.ApplicationScanAssociationModel's doc comment. Scope has no `omitempty`: an
// explicit `[]` clears every previously configured scope entry (confirmed by capture), which
// a nil slice would instead marshal as JSON null. OrgScan is a *bool (not bool) with
// `omitempty` so the provider can send it only when org_scan is explicitly present in
// config - a plain bool with omitempty would make it impossible to ever explicitly request
// false, and without omitempty a zero-value bool would be sent as false on every request
// that doesn't care about org_scan at all.
type ApplicationScanScheduleProperties struct {
	AppID   string                 `json:"appId"`
	Scope   []ApplicationScanScope `json:"scope"`
	OrgScan *bool                  `json:"orgScan,omitempty"`
}

// ApplicationScheduleScanTask - the create/update request shape for a single scheduled scan
// under an application's scan task-service. StartTime is a *string ("HH:MM"): Hourly
// schedules send an explicit JSON null (confirmed by capture), so a nil pointer is
// meaningful here and must not be omitted. FrequencyInterval is likewise a *int since Daily
// sends explicit null. Description was never exercised as non-empty in the capture this was
// designed from - it's included with `omitempty` (unlike resource manager's schedule scan,
// which always sends it) so it's simply left out of the request when unset, rather than
// asserting untested behavior for an explicit empty string.
type ApplicationScheduleScanTask struct {
	Name              string                            `json:"name"`
	Description       string                            `json:"description,omitempty"`
	StartTime         *string                           `json:"startTime"`
	FrequencyType     string                            `json:"frequencyType"`
	FrequencyInterval *int                              `json:"frequencyInterval"`
	Properties        ApplicationScanScheduleProperties `json:"properties"`
}

// ApplicationScheduleScanTaskDetail - the response/list shape for an application scan
// schedule task. StartTime here is an [hour, minute] pair, unlike the "HH:MM"/null
// ApplicationScheduleScanTask sends on write. Modified is 0 (JSON null) until the task's
// first update.
type ApplicationScheduleScanTaskDetail struct {
	TaskID            string                            `json:"taskId,omitempty"`
	TaskServiceID     string                            `json:"taskServiceId,omitempty"`
	TenantNamespace   string                            `json:"tenantNamespace,omitempty"`
	Name              string                            `json:"name"`
	Description       string                            `json:"description"`
	Properties        ApplicationScanScheduleProperties `json:"properties"`
	StartTime         []int                             `json:"startTime"`
	FrequencyType     string                            `json:"frequencyType"`
	FrequencyInterval *int                              `json:"frequencyInterval"`
	CreatedBy         string                            `json:"createdBy,omitempty"`
	Created           int64                             `json:"created,omitempty"`
	Modified          int64                             `json:"modified,omitempty"`
	ModifiedBy        string                            `json:"modifiedBy,omitempty"`
	NextRun           int64                             `json:"nextRun,omitempty"`
}

// ResourceTypePermission - Model for resource type permissions
type ResourceTypePermission struct {
	PermissionID      string        `json:"permissionId,omitempty"`
	Name              string        `json:"name"`
	Description       string        `json:"description,omitempty"`
	ResourceTypeID    string        `json:"resourceTypeId"`
	ResourceTypeName  string        `json:"resourceTypeName,omitempty"`
	IsDraft           bool          `json:"isDraft"`
	Version           string        `json:"version,omitempty"`
	CheckinTimeLimit  int           `json:"checkinTimeLimit,omitempty"`
	CheckoutTimeLimit int           `json:"checkoutTimeLimit,omitempty"`
	ShowOrigCreds     bool          `json:"showOrigCreds,omitempty"`
	InlineFileExists  bool          `json:"inlineFileExists,omitempty"`
	ResponseTemplates []interface{} `json:"responseTemplates,omitempty"`
	CheckinFileName   string        `json:"checkinFileName,omitempty"`
	CheckoutFileName  string        `json:"checkoutFileName,omitempty"`
	Variables         []interface{} `json:"variables,omitempty"`
	// VariableDefaults is a pointer so the two cases the API needs can both be expressed:
	// nil omits the key (required on create, which rejects variableDefaults), while a
	// pointer to an empty slice sends [] on update so removed defaults are cleared.
	VariableDefaults *[]ResourceTypePermissionVariableDefault `json:"variableDefaults,omitempty"`
}

// ResourceTypePermissionVariableDefault is the default value of one permission variable.
// Type is sent as "string" on update and is not returned on read.
type ResourceTypePermissionVariableDefault struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

type ResourceTypePermissiosUploadUrls struct {
	CheckInUrl  string `json:"checkinURL,omitempty"`
	CheckOutUrl string `json:"checkoutURL,omitempty"`
}

// Resource Label Resource - godoc
type ResourceLabel struct {
	LabelId     string               `json:"keyId,omitempty"`
	Name        string               `json:"keyName,omitempty"`
	Description string               `json:"description,omitempty"`
	Internal    bool                 `json:"internal,omitempty"`
	LabelColor  string               `json:"labelColor,omitempty"`
	Values      []ResourceLabelValue `json:"values,omitempty"`
}

type ResourceLabelValue struct {
	ValueId     string `json:"valueId,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	CreatedBy   int    `json:"createdBy,omitempty"`
	UpdatedBy   int    `json:"updatedBy,omitempty"`
	CreatedOn   string `json:"createdOn,omitempty"`
	UpdatedOn   string `json:"updatedOn,omitempty"`
}

// ResourceManagerProfile - godoc
type ResourceManagerProfile struct {
	ProfileId             string              `json:"profileId,omitempty"`
	Name                  string              `json:"name,omitempty"`
	Description           *string             `json:"description,omitempty"`
	ExpirationDuration    int                 `json:"expirationDuration,omitempty"`
	Status                string              `json:"status,omitempty"`
	Associations          map[string][]string `json:"associations,omitempty"`
	ResourceLabelColorMap map[string]string   `json:"resourceLabelColorMap,omitempty"`
	// DelegationEnabled must NOT use omitempty: Go omits false for bool with omitempty,
	// which would prevent the PATCH from ever setting delegation to false.
	DelegationEnabled             bool        `json:"delegationEnabled"`
	PolicyOrderingEnabled         bool        `json:"policyOrderingEnabled,omitempty"`
	ExclusiveCheckout             bool        `json:"exclusiveCheckout"`
	Extendable                    bool        `json:"extendable"`
	NotificationPriorToExpiration *int64      `json:"notificationPriorToExpiration,omitempty"`
	ExtensionDuration             *int64      `json:"extensionDuration,omitempty"`
	ExtensionLimit                interface{} `json:"extensionLimit,omitempty"`
}

// ResourceManagerProfilePolicy - godoc
type ResourceManagerProfilePolicy struct {
	ProfileID      string              `json:"profileId,omitempty"`
	PolicyID       string              `json:"id,omitempty"`
	Name           string              `json:"name,omitempty"`
	Description    string              `json:"description"`
	Condition      string              `json:"condition"`
	Members        interface{}         `json:"members"`
	Consumer       string              `json:"consumer"`
	AccessType     string              `json:"accessType"`
	IsActive       bool                `json:"isActive"`
	IsDraft        bool                `json:"isDraft"`
	IsReadOnly     bool                `json:"isReadOnly"`
	ResourceLabels map[string][]string `json:"resourceLabels"`
	Order          int                 `json:"order,omitempty"`
}

// Resource Manager Profile Permission - godoc
type ResourceManagerProfilePermission struct {
	ProfilID         string `json:"profileID,omitempty"`
	PermissionID     string `json:"permissionId,omitempty"`
	PermissionName   string `json:"permissionName,omitempty"`
	Description      string `json:"description,omitempty"`
	Version          string `json:"version,omitempty"`
	ResourceTypeId   string `json:"resourceTypeId,omitempty"`
	ResourceTypeName string `json:"resourceTypeName,omitempty"`
	// Variables has no omitempty: an empty list must still be sent so that variables
	// removed from the config are cleared on the backend.
	Variables []map[string]interface{} `json:"variables"`
}

// Resource Manager Permissions - godoc
type ResourceManagerPermissions struct {
	Permissions []map[string]interface{} `json:"data"`
}

// TagOwnerEntity - an entity (user or tag) that owns a tag
type TagOwnerEntity struct {
	RelatedEntityID   string `json:"relatedEntityId,omitempty"`
	RelatedEntityName string `json:"relatedEntityName,omitempty"`
	RelatedEntityType string `json:"relatedEntityType"`
}

// TagOwnerRelationships - the relationships block containing owners
type TagOwnerRelationships struct {
	Owners []TagOwnerEntity `json:"owners"`
}

// TagWithOwners - tag with owner relationships; used for GET /api/user-tags/{id} and PATCH /api/user-tags.
// PATCH /api/user-tags replaces requestable and attributes with whatever the body carries, so an
// owners update must resend the tag's current values or they are cleared.
type TagWithOwners struct {
	TagID         string                `json:"userTagId"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Requestable   *bool                 `json:"requestable,omitempty"`
	Attributes    []TagAttribute        `json:"attributes"`
	Relationships TagOwnerRelationships `json:"relationships"`
}

// Server Access Resource - godoc
type ServerAccessResource struct {
	ResourceID                  string                   `json:"resourceId,omitempty"`
	Name                        string                   `json:"name"`
	Description                 string                   `json:"description"`
	ResourceType                ServerAccessResourceType `json:"resourceType"`
	ResourceTypeParameterValues map[string]string        `json:"paramValues"`
	ResourceLabels              map[string][]string      `json:"resourceLabels"`
}

// Server Access Resource Type - godoc
type ServerAccessResourceType struct {
	ResourceTypeID string `json:"id"`
	Name           string `json:"name"`
}

// Broker Pool - godoc
type BrokerPool struct {
	BrokerPoolID string `json:"brokerPoolId,omitempty"`
	Name         string `json:"brokerPoolName"`
	Description  string `json:"brokerPoolDesc,omitempty"`
	Count        int    `json:"brokerCount,omitempty"`
}

// Resource Manager Resource-Policy - godoc
type ResourceManagerResourcePolicy struct {
	PolicyID       string              `json:"id,omitempty"`
	Name           string              `json:"name,omitempty"`
	Description    string              `json:"description"`
	Condition      string              `json:"condition"`
	Members        interface{}         `json:"members"`
	Consumer       string              `json:"consumer"`
	AccessType     string              `json:"accessType"`
	AccessLevel    string              `json:"accessLevel"`
	IsActive       bool                `json:"isActive"`
	IsDraft        bool                `json:"isDraft"`
	IsReadOnly     bool                `json:"isReadOnly"`
	ResourceLabels map[string][]string `json:"resourceLabels"`
}

// RemoteBrokerPool - a broker pool as returned by the remote-broker pools API
// (GET/PUT /resource-manager/remote-broker/pools/{pool-id} and the pools list).
type RemoteBrokerPool struct {
	PoolID            string `json:"pool-id,omitempty"`
	Name              string `json:"name"`
	Description       string `json:"description,omitempty"`
	BrokerCount       int    `json:"broker-count,omitempty"`
	KeepAliveSeconds  int    `json:"keep-alive-seconds,omitempty"`
	DisconnectSeconds int    `json:"disconnect-seconds,omitempty"`
	// AuthenticationToken is only returned by the create call: it holds the value of the
	// pool's automatically created "default" token.
	AuthenticationToken string `json:"authentication-token,omitempty"`
}

// RemoteBrokerPoolCreateRequest - body of POST /resource-manager/remote-broker/pools.
// The timings are optional: when left at zero they are not sent and Britive applies its
// defaults (60 and 86400).
type RemoteBrokerPoolCreateRequest struct {
	Name              string `json:"name"`
	Description       string `json:"description,omitempty"`
	KeepAliveSeconds  int    `json:"keep-alive-seconds,omitempty"`
	DisconnectSeconds int    `json:"disconnect-seconds,omitempty"`
}

// RemoteBrokerPoolUpdateRequest - body of PUT /resource-manager/remote-broker/pools/{pool-id}.
// The API replaces the whole pool, and name, keep-alive-seconds and disconnect-seconds are
// required, so they are always sent.
type RemoteBrokerPoolUpdateRequest struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	KeepAliveSeconds  int    `json:"keep-alive-seconds"`
	DisconnectSeconds int    `json:"disconnect-seconds"`
}

// RemoteBrokerPoolPage - one page of GET /resource-manager/remote-broker/pools.
type RemoteBrokerPoolPage struct {
	Data             []RemoteBrokerPool `json:"data"`
	LastEvaluatedKey string             `json:"lastEvaluatedKey,omitempty"`
	ResultSize       int                `json:"resultSize"`
}

// RemoteBrokerPoolToken - an authentication token of a broker pool.
type RemoteBrokerPoolToken struct {
	PoolID       string `json:"pool-id,omitempty"`
	TokenName    string `json:"token-name"`
	Description  string `json:"description,omitempty"`
	TokenValue   string `json:"token-value,omitempty"`
	Created      string `json:"created,omitempty"`
	LastAccessed string `json:"lastAccessed,omitempty"`
	Status       string `json:"status,omitempty"`
}

// RemoteBrokerPoolTokenCreateRequest - body of POST .../pools/{pool-id}/tokens.
type RemoteBrokerPoolTokenCreateRequest struct {
	TokenName   string `json:"token-name"`
	Description string `json:"description,omitempty"`
}

// RemoteBrokerPoolTokenUpdateRequest - body of PATCH .../pools/{pool-id}/tokens/{token-name}.
// Only the fields that are set are sent; status and description can be sent together.
type RemoteBrokerPoolTokenUpdateRequest struct {
	Status      *string `json:"status,omitempty"`
	Description *string `json:"description,omitempty"`
}

// RemoteBrokerPoolLabel - a label (key and values) assigned to a broker pool.
type RemoteBrokerPoolLabel struct {
	Key         string   `json:"key,omitempty"`
	LabelValues []string `json:"label-values"`
}

// RemoteBroker - a broker registered in a broker pool.
type RemoteBroker struct {
	PoolID          string `json:"pool-id"`
	PoolName        string `json:"pool-name"`
	BrokerID        string `json:"broker-id"`
	BrokerName      string `json:"broker-name"`
	Status          string `json:"status"`
	StatusTimestamp string `json:"status-timestamp"`
	Created         string `json:"created"`
}

// RemoteBrokerPage - one page of GET .../pools/{pool-id}/brokers/paginated.
type RemoteBrokerPage struct {
	Data             []RemoteBroker `json:"data"`
	LastEvaluatedKey string         `json:"lastEvaluatedKey,omitempty"`
	ResultSize       int            `json:"resultSize"`
}

// BrokerPoolLinkedResource - a resource linked to a broker pool, as returned by
// GET /resource-manager/resources?filter=brokerPool eq {pool-id}.
type BrokerPoolLinkedResource struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	ResourceTypeName string `json:"resourceTypeName"`
}

// BrokerPoolLinkedResourcePage - one page of the linked-resources query.
type BrokerPoolLinkedResourcePage struct {
	Count int                        `json:"count"`
	Page  int                        `json:"page"`
	Size  int                        `json:"size"`
	Data  []BrokerPoolLinkedResource `json:"data"`
}

// SAMLSettings - a SAML identity provider configuration of the tenant
type SAMLSettings struct {
	ID                     int64  `json:"id"`
	Issuer                 string `json:"issuer"`
	X509CertExpirationDate string `json:"x509CertExpirationDate"`
	SignInURL              string `json:"signInUrl"`
	SignOutURL             string `json:"signOutUrl"`
}

// ServiceIdentityRelationship - one owner or On Behalf Of (delegate) entry of a service identity.
// A request may carry relatedEntityId, relatedEntityName, or both; a GET always returns both.
type ServiceIdentityRelationship struct {
	RelatedEntityID   string `json:"relatedEntityId,omitempty"`
	RelatedEntityName string `json:"relatedEntityName,omitempty"`
	RelatedEntityType string `json:"relatedEntityType"`
	RelationType      string `json:"relationType,omitempty"`
}

// ServiceIdentityRelationships - the owners and delegates of a service identity.
type ServiceIdentityRelationships struct {
	Owners    []ServiceIdentityRelationship `json:"owners"`
	Delegates []ServiceIdentityRelationship `json:"delegates"`
}

// ServiceIdentityAttribute - one custom attribute value of a service identity. A multi-valued
// attribute appears once per value. ID is the row ID Britive gives each stored value; a PATCH that
// keeps a value sends its row ID, and one without an ID adds the value as a new row.
type ServiceIdentityAttribute struct {
	ID             *int64 `json:"id,omitempty"`
	AttributeID    string `json:"attributeId"`
	AttributeName  string `json:"attributeName,omitempty"`
	AttributeValue string `json:"attributeValue"`
}

// ServiceIdentity - a service identity as returned by GET /api/users/{id}.
type ServiceIdentity struct {
	UserID                string                        `json:"userId,omitempty"`
	Name                  string                        `json:"name,omitempty"`
	Description           string                        `json:"description,omitempty"`
	Type                  string                        `json:"type,omitempty"`
	BusinessUse           string                        `json:"businessUse,omitempty"`
	Category              string                        `json:"category,omitempty"`
	Status                string                        `json:"status,omitempty"`
	ServiceIdentityType   string                        `json:"serviceIdentityType,omitempty"`
	TokenExpiresOn        string                        `json:"tokenExpiresOn,omitempty"`
	TokenExpirationInDays *int64                        `json:"tokenExpirationInDays,omitempty"`
	Relationships         *ServiceIdentityRelationships `json:"relationships,omitempty"`
	Attributes            []ServiceIdentityAttribute    `json:"attributes,omitempty"`
}

// ServiceIdentityCreateRequest - body of POST /api/users. It never creates a token.
type ServiceIdentityCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	BusinessUse string `json:"businessUse"`
	Category    string `json:"category"`
	Status      string `json:"status"`
}

// ServiceIdentityUpdateRequest - body of PATCH /api/users/{id}. Britive replaces relationships and
// attributes with what the body carries, so the full lists are always sent.
type ServiceIdentityUpdateRequest struct {
	Name          string                       `json:"name"`
	Description   string                       `json:"description"`
	Type          string                       `json:"type"`
	BusinessUse   string                       `json:"businessUse"`
	Category      string                       `json:"category"`
	Relationships ServiceIdentityRelationships `json:"relationships"`
	Attributes    []ServiceIdentityAttribute   `json:"attributes"`
}

// WorkloadIdentityProviderAttributeMap - an attribute a workload identity provider can match on.
type WorkloadIdentityProviderAttributeMap struct {
	IdpAttr   string `json:"idpAttr"`
	UserAttr  string `json:"userAttr"`
	MatchType string `json:"matchType"`
}

// WorkloadIdentityProvider - an OIDC or AWS provider used by federated service identities.
// These are separate from the sign-in identity providers under /api/identity-providers.
type WorkloadIdentityProvider struct {
	ID               int64                                  `json:"id"`
	Name             string                                 `json:"name"`
	IdpType          string                                 `json:"idpType"`
	Description      string                                 `json:"description"`
	AttributesMap    []WorkloadIdentityProviderAttributeMap `json:"attributesMap"`
	ValidationWindow int64                                  `json:"validationWindow"`
	MaxDuration      int64                                  `json:"maxDuration"`
}

// ServiceIdentityMappingAttribute - an attribute (by ID) and the values a workload token must match.
type ServiceIdentityMappingAttribute struct {
	AttrID string   `json:"attrId"`
	Values []string `json:"values"`
}

// ServiceIdentityFederatedRequest - body of POST /api/workload/users/{id}/identity-provider.
type ServiceIdentityFederatedRequest struct {
	IdpID             int64                             `json:"idpId"`
	TokenDuration     int64                             `json:"tokenDuration"`
	MappingAttributes []ServiceIdentityMappingAttribute `json:"mappingAttributes"`
}

// ServiceIdentityFederated - federated settings of a service identity.
type ServiceIdentityFederated struct {
	Idp               *WorkloadIdentityProvider         `json:"idp"`
	TokenDuration     int64                             `json:"tokenDuration"`
	MappingAttributes []ServiceIdentityMappingAttribute `json:"mappingAttributes"`
}

// PermissionLabel - a tenant-wide label that can be applied to application permissions
// (GET/POST /api/permission-labels, GET/PATCH/DELETE /api/permission-labels/{id}).
type PermissionLabel struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// LabelColor is a pointer because a PATCH that leaves it out keeps the old color:
	// clearing it takes an explicit "" (the API then stores null).
	LabelColor *string                `json:"labelColor,omitempty"`
	Values     []PermissionLabelValue `json:"values"`
}

// PermissionLabelValue - one allowed value of a permission label. On PATCH, a value sent
// with its ID is kept, a value without an ID is created, and a value left out is removed.
type PermissionLabelValue struct {
	ID          string `json:"id,omitempty"`
	Value       string `json:"value"`
	Description string `json:"description"`
}

// PermissionLabelList - list response of GET /api/permission-labels.
type PermissionLabelList struct {
	Count int               `json:"count"`
	Data  []PermissionLabel `json:"data"`
}

// SecurityPolicySettings - GET/PATCH /api/security-policies/apps/{appId}/settings.
// PATCH takes a partial body, so both fields are pointers and only the one being
// changed is sent.
type SecurityPolicySettings struct {
	Enabled               *bool `json:"enabled,omitempty"`
	PrioritizationEnabled *bool `json:"prioritizationEnabled,omitempty"`
}

// SecurityPolicy - a label-based security policy on an application
// (/api/security-policies/apps/{appId}/policies).
type SecurityPolicy struct {
	ID          string                    `json:"id,omitempty"`
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Status      string                    `json:"status,omitempty"`
	Priority    *int                      `json:"priority,omitempty"`
	Condition   []SecurityPolicyCondition `json:"condition"`
	Controls    SecurityPolicyControls    `json:"controls"`
	CreatedOn   string                    `json:"createdOn,omitempty"`
	UpdatedOn   string                    `json:"updatedOn,omitempty"`
}

// SecurityPolicyCondition - one label of a security policy condition. The label and its
// values are referenced by name. Values of one label are ORed; different labels are ANDed.
type SecurityPolicyCondition struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// SecurityPolicyControls - the controls a matching security policy applies at checkout.
// Unset controls are omitted from requests; the API returns them as null or {}.
type SecurityPolicyControls struct {
	IPAddress             *string                     `json:"ipAddress,omitempty"`
	TimeOfAccess          *SecurityPolicyTimeOfAccess `json:"timeOfAccess,omitempty"`
	StepUpCondition       *SecurityPolicyStepUp       `json:"stepUpCondition,omitempty"`
	ProfileTimeoutMinutes *int                        `json:"profileTimeoutMinutes,omitempty"`
}

// SecurityPolicyTimeOfAccess - holds exactly one of DaysSchedule or DateSchedule.
type SecurityPolicyTimeOfAccess struct {
	DaysSchedule *SecurityPolicyDaysSchedule `json:"daysSchedule,omitempty"`
	DateSchedule *SecurityPolicyDateSchedule `json:"dateSchedule,omitempty"`
}

// SecurityPolicyDaysSchedule - a recurring weekly window; times are HH:MM:SS.
type SecurityPolicyDaysSchedule struct {
	FromTime string   `json:"fromTime"`
	ToTime   string   `json:"toTime"`
	Timezone string   `json:"timezone"`
	Days     []string `json:"days"`
}

// SecurityPolicyDateSchedule - a one-off window; dates are "YYYY-MM-DD HH:MM:SS".
type SecurityPolicyDateSchedule struct {
	FromDate string `json:"fromDate"`
	ToDate   string `json:"toDate"`
	Timezone string `json:"timezone"`
}

// SecurityPolicyStepUp - step-up verification. The API also returns enforceFactor and
// forRegistration (always false in captures); the UI never sends them, so neither does this.
// An unset control comes back as {}, which decodes to an empty Factor.
type SecurityPolicyStepUp struct {
	Factor       string `json:"factor,omitempty"`
	AlwaysPrompt bool   `json:"alwaysPrompt"`
}

// SecurityPolicyList - list response of GET /api/security-policies/apps/{appId}/policies.
type SecurityPolicyList struct {
	Count int              `json:"count"`
	Data  []SecurityPolicy `json:"data"`
}
