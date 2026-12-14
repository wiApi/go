package wi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
)

// GroupsClient calls the group routes of one session (/groups/*, the session
// sent as the session_id query parameter). Obtain it from [SessionClient.Groups].
//
// Most changes require the session to be a group admin; WhatsApp refusals come
// back as 403 ([CodeChatRefused], [CodeGroupAdminsOnly], [CodeNotInGroup]).
type GroupsClient struct {
	session string
	client  *Client
}

func (g *GroupsClient) post(ctx context.Context, path string, body, out any) error {
	r := request{method: http.MethodPost, path: path, body: body, session: g.session}
	_, err := g.client.send(ctx, r, out)
	return err
}

// ─── Types ────────────────────────────────────────────────────────────────────

// MemberAddMode says who can add members to a group.
type MemberAddMode string

const (
	// MemberAddAdmins lets only admins add members.
	MemberAddAdmins MemberAddMode = "admin_add"
	// MemberAddAll lets any participant add members.
	MemberAddAll MemberAddMode = "all_member_add"
)

// GroupParticipant is a member of a group.
type GroupParticipant struct {
	// JID is the main address; it may be an @lid.
	JID string `json:"jid"`
	// LID is the @lid form, when known.
	LID string `json:"lid,omitempty"`
	// PN is the phone JID, when known.
	PN           string `json:"pn,omitempty"`
	IsAdmin      bool   `json:"isAdmin"`
	IsSuperAdmin bool   `json:"isSuperAdmin"`
}

// GroupSelf is the role of the session in a group.
type GroupSelf struct {
	JID          string `json:"jid"`
	IsAdmin      bool   `json:"isAdmin"`
	IsSuperAdmin bool   `json:"isSuperAdmin"`
}

// GroupSummary is one group of [GroupsClient.List]. Every field may be unset
// because Fields picks which ones come back; Extra keeps any other field.
type GroupSummary struct {
	JID   string `json:"jid,omitempty"`
	Name  string `json:"name,omitempty"`
	Topic string `json:"topic,omitempty"`
	// Participants is the member count.
	Participants int `json:"participants,omitempty"`
	// ParticipantList holds the members, only with ListGroupsOptions.Participants.
	ParticipantList []GroupParticipant `json:"participantList,omitempty"`
	// Announce: only admins send messages. Nil when not returned.
	Announce *bool `json:"announce,omitempty"`
	// Locked: only admins edit name, topic and photo. Nil when not returned.
	Locked               *bool         `json:"locked,omitempty"`
	MemberAddMode        MemberAddMode `json:"memberAddMode,omitempty"`
	JoinApprovalRequired *bool         `json:"joinApprovalRequired,omitempty"`
	// Score is the search relevance (0 to 1), only with a Query.
	Score *float64 `json:"score,omitempty"`
	// Extra holds the fields this version does not know.
	Extra map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the known fields and keeps the rest in Extra.
func (g *GroupSummary) UnmarshalJSON(b []byte) error {
	type plain GroupSummary
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	extra, err := extraFields(b, p)
	if err != nil {
		return err
	}
	*g = GroupSummary(p)
	g.Extra = extra
	return nil
}

// extraFields returns the keys of the JSON object b that the json tags of the
// struct known do not name.
func extraFields(b []byte, known any) (map[string]json.RawMessage, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	t := reflect.TypeOf(known)
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		delete(all, name)
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

// ListGroupsOptions tunes [GroupsClient.List]. The zero value lists every group.
type ListGroupsOptions struct {
	// Query searches by name (or number, 4+ digits); results come with Score.
	// The default Limit with a Query is 20.
	Query string
	// Fields picks the fields of each item, e.g. {"jid", "name"}. It turns on
	// server pagination (max 200 per page).
	Fields []string
	// Participants true includes the member list of each group. Nil keeps the server default.
	Participants *bool
	Limit        int
	Offset       int
}

// ListGroupsResult is returned by [GroupsClient.List].
type ListGroupsResult struct {
	Groups []GroupSummary
	// Total is the X-Total-Count before pagination. Nil unless Query, Fields,
	// Limit or Offset was sent.
	Total *int
}

// GroupInfo is the detail of one group.
type GroupInfo struct {
	JID   string `json:"jid"`
	Name  string `json:"name"`
	Topic string `json:"topic,omitempty"`
	// Participants is the member count; the members are in ParticipantList.
	Participants int `json:"participants"`
	// Announce: only admins send messages.
	Announce bool `json:"announce"`
	// Locked: only admins edit name, topic and photo.
	Locked               bool          `json:"locked"`
	MemberAddMode        MemberAddMode `json:"memberAddMode,omitempty"`
	JoinApprovalRequired *bool         `json:"joinApprovalRequired,omitempty"`
	Owner                string        `json:"owner,omitempty"`
	Created              string        `json:"created,omitempty"`
	Admins               []string      `json:"admins,omitempty"`
	// Me is the role of the session in the group.
	Me              *GroupSelf         `json:"me,omitempty"`
	PictureURL      string             `json:"pictureUrl,omitempty"`
	ParticipantList []GroupParticipant `json:"participantList,omitempty"`
	// Extra holds the fields this version does not know.
	Extra map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the known fields and keeps the rest in Extra.
func (g *GroupInfo) UnmarshalJSON(b []byte) error {
	type plain GroupInfo
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	extra, err := extraFields(b, p)
	if err != nil {
		return err
	}
	*g = GroupInfo(p)
	g.Extra = extra
	return nil
}

// GroupInfoResult is returned by [GroupsClient.Info], [GroupsClient.Create] and
// [GroupsClient.InviteInfo].
type GroupInfoResult struct {
	Success bool      `json:"success"`
	Group   GroupInfo `json:"group"`
}

// CreateGroupParams are the parameters for [GroupsClient.Create].
type CreateGroupParams struct {
	Name string `json:"name"`
	// Participants are phone numbers (international format) or JIDs.
	Participants []string `json:"participants"`
	// Description is set right after the group is created.
	Description string `json:"description,omitempty"`
}

// ParticipantAction is what [GroupsClient.UpdateParticipants] does to members.
type ParticipantAction string

const (
	ParticipantAdd     ParticipantAction = "add"
	ParticipantRemove  ParticipantAction = "remove"
	ParticipantPromote ParticipantAction = "promote"
	ParticipantDemote  ParticipantAction = "demote"
)

// UpdateParticipantsParams are the parameters for [GroupsClient.UpdateParticipants].
type UpdateParticipantsParams struct {
	GroupJID string `json:"groupJid"`
	// Participants are phone numbers or JIDs. One that cannot be resolved fails the whole request.
	Participants []string          `json:"participants"`
	Action       ParticipantAction `json:"action"`
}

// ParticipantResult is the outcome for one member of an update.
type ParticipantResult struct {
	JID string `json:"jid"`
	// PN is the phone JID, when known.
	PN      string `json:"pn,omitempty"`
	Success bool   `json:"success"`
	// Status is WhatsApp's code when it failed: 403 privacy or not allowed,
	// 404 not on WhatsApp, 409 already a member.
	Status int `json:"status,omitempty"`
}

// UpdateParticipantsResult is returned by [GroupsClient.UpdateParticipants].
type UpdateParticipantsResult struct {
	// Success is true only when every member was applied; check Participants for each one.
	Success      bool                `json:"success"`
	Participants []ParticipantResult `json:"participants"`
}

// GroupInvite identifies an invite to look up or join: build it with
// [InviteCode], [InviteLink] or [InviteMessage].
type GroupInvite struct {
	// InviteCode is the last part of the invite link.
	InviteCode string `json:"inviteCode,omitempty"`
	// Link is the full invite link.
	Link string `json:"link,omitempty"`
	// GroupJID, InviterJID and Expiration come from an invite that arrived as a message.
	GroupJID   string `json:"groupJid,omitempty"`
	InviterJID string `json:"inviterJid,omitempty"`
	// Expiration is the Unix time (seconds) the invite expires.
	Expiration int64 `json:"expiration,omitempty"`
}

// InviteCode is an invite by code (the last part of the link).
func InviteCode(code string) GroupInvite { return GroupInvite{InviteCode: code} }

// InviteLink is an invite by full link.
func InviteLink(link string) GroupInvite { return GroupInvite{Link: link} }

// InviteMessage is an invite that arrived as a message. expiration is Unix
// seconds, or 0 when unknown.
func InviteMessage(groupJID, inviterJID, code string, expiration int64) GroupInvite {
	return GroupInvite{GroupJID: groupJID, InviterJID: inviterJID, InviteCode: code, Expiration: expiration}
}

// GroupRole is a member's role in a group. The set is open.
type GroupRole string

const (
	RoleParticipant GroupRole = "participant"
	RoleAdmin       GroupRole = "admin"
	RoleSuperAdmin  GroupRole = "superadmin"
)

// DetailedParticipant is a member with its role.
type DetailedParticipant struct {
	JID  string    `json:"jid"`
	Role GroupRole `json:"role"`
	// PhoneNumber is the phone JID, when the server knows it.
	PhoneNumber string `json:"phoneNumber,omitempty"`
	LID         string `json:"lid,omitempty"`
}

// DetailedParticipantsResult is returned by [GroupsClient.ParticipantsDetailed].
type DetailedParticipantsResult struct {
	GroupJID     string                `json:"groupJid"`
	Participants []DetailedParticipant `json:"participants"`
}

// InviteLinkResult is returned by [GroupsClient.InviteLink] and [GroupsClient.RevokeInviteLink].
type InviteLinkResult struct {
	Success bool   `json:"success,omitempty"`
	Link    string `json:"link"`
}

// JoinGroupResult is returned by [GroupsClient.Join].
type JoinGroupResult struct {
	Success  bool   `json:"success"`
	GroupJID string `json:"groupJid"`
	JID      string `json:"jid,omitempty"`
}

// GroupOperationResult is the engine's answer to the group setting routes.
type GroupOperationResult struct {
	Success bool `json:"success,omitempty"`
}

// SendGroupInviteParams are the parameters for [GroupsClient.SendInvite].
type SendGroupInviteParams struct {
	GroupJID string `json:"groupJid"`
	// Numbers or JIDs that receive the invite.
	Numbers []string `json:"numbers"`
	// Description is the caption shown on the invite card.
	Description string `json:"description,omitempty"`
}

// SendGroupInviteResult is returned by [GroupsClient.SendInvite].
type SendGroupInviteResult struct {
	Sent []string `json:"sent"`
	// Failed is empty when every number got the invite.
	Failed []string `json:"failed,omitempty"`
}

// GroupJoinRequest is a pending request to join a group.
type GroupJoinRequest struct {
	JID         string `json:"jid"`
	RequestedAt string `json:"requestedAt"`
}

// JoinRequestAction is what [GroupsClient.UpdateJoinRequests] does.
type JoinRequestAction string

const (
	JoinRequestApprove JoinRequestAction = "approve"
	JoinRequestReject  JoinRequestAction = "reject"
)

// UpdateJoinRequestsParams are the parameters for [GroupsClient.UpdateJoinRequests].
type UpdateJoinRequestsParams struct {
	GroupJID string            `json:"groupJid"`
	JIDs     []string          `json:"jids"`
	Action   JoinRequestAction `json:"action"`
}

// UpdatedParticipant is a member a join-request update applied to.
type UpdatedParticipant struct {
	JID         string    `json:"jid"`
	Role        GroupRole `json:"role,omitempty"`
	PhoneNumber string    `json:"phoneNumber,omitempty"`
	LID         string    `json:"lid,omitempty"`
}

// Ephemeral is a disappearing-messages duration in seconds.
type Ephemeral int

const (
	EphemeralOff     Ephemeral = 0
	Ephemeral24Hours Ephemeral = 86400
	Ephemeral7Days   Ephemeral = 604800
	Ephemeral90Days  Ephemeral = 7776000
)

// ─── Methods ──────────────────────────────────────────────────────────────────

// List lists the session's groups (GET /sessions/{id}/groups). With a Query the
// results are sorted by relevance (Score); with Query, Fields, Limit or Offset
// the server paginates and Total carries X-Total-Count.
func (g *GroupsClient) List(ctx context.Context, opts ListGroupsOptions) (*ListGroupsResult, error) {
	r := request{method: http.MethodGet, path: "/sessions/" + segment(g.session) + "/groups"}
	if opts.Query != "" {
		r.setQuery("query", opts.Query)
	}
	if len(opts.Fields) > 0 {
		r.setQuery("fields", strings.Join(opts.Fields, ","))
	}
	if opts.Participants != nil {
		r.setQuery("participants", strconv.FormatBool(*opts.Participants))
	}
	if opts.Limit > 0 {
		r.setQuery("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Offset > 0 {
		r.setQuery("offset", strconv.Itoa(opts.Offset))
	}

	var raw json.RawMessage
	h, err := g.client.send(ctx, r, &raw)
	if err != nil {
		return nil, err
	}
	res := &ListGroupsResult{Groups: []GroupSummary{}}
	if t := h.Get("X-Total-Count"); t != "" {
		if n, err := strconv.Atoi(t); err == nil && n >= 0 {
			res.Total = &n
		}
	}
	if len(raw) == 0 {
		return res, nil
	}
	// The body is an array; {"groups": [...]} is accepted too.
	if err := json.Unmarshal(raw, &res.Groups); err != nil {
		var wrapped struct {
			Groups []GroupSummary `json:"groups"`
		}
		if err := json.Unmarshal(raw, &wrapped); err != nil {
			return nil, err
		}
		if wrapped.Groups != nil {
			res.Groups = wrapped.Groups
		}
	}
	return res, nil
}

// Create creates a group and adds the participants.
func (g *GroupsClient) Create(ctx context.Context, p CreateGroupParams) (*GroupInfoResult, error) {
	var out GroupInfoResult
	if err := g.post(ctx, "/groups/create", p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateParticipants adds, removes, promotes or demotes members. Admins only.
// The request succeeds once WhatsApp answers; each member's outcome is in
// Participants (Success false with WhatsApp's Status).
func (g *GroupsClient) UpdateParticipants(ctx context.Context, p UpdateParticipantsParams) (*UpdateParticipantsResult, error) {
	var out UpdateParticipantsResult
	if err := g.post(ctx, "/groups/participants", p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *GroupsClient) AddParticipants(ctx context.Context, groupJID string, participants []string) (*UpdateParticipantsResult, error) {
	return g.UpdateParticipants(ctx, UpdateParticipantsParams{GroupJID: groupJID, Participants: participants, Action: ParticipantAdd})
}

func (g *GroupsClient) RemoveParticipants(ctx context.Context, groupJID string, participants []string) (*UpdateParticipantsResult, error) {
	return g.UpdateParticipants(ctx, UpdateParticipantsParams{GroupJID: groupJID, Participants: participants, Action: ParticipantRemove})
}

// PromoteParticipants makes members admins.
func (g *GroupsClient) PromoteParticipants(ctx context.Context, groupJID string, participants []string) (*UpdateParticipantsResult, error) {
	return g.UpdateParticipants(ctx, UpdateParticipantsParams{GroupJID: groupJID, Participants: participants, Action: ParticipantPromote})
}

// DemoteParticipants removes admin rights.
func (g *GroupsClient) DemoteParticipants(ctx context.Context, groupJID string, participants []string) (*UpdateParticipantsResult, error) {
	return g.UpdateParticipants(ctx, UpdateParticipantsParams{GroupJID: groupJID, Participants: participants, Action: ParticipantDemote})
}

// Info returns the group details: members, admins, settings and the session's own role (Me).
func (g *GroupsClient) Info(ctx context.Context, groupJID string) (*GroupInfoResult, error) {
	var out GroupInfoResult
	if err := g.post(ctx, "/groups/info", map[string]string{"groupJid": groupJID}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ParticipantsDetailed returns the members with their role and phone JID when known.
func (g *GroupsClient) ParticipantsDetailed(ctx context.Context, groupJID string) (*DetailedParticipantsResult, error) {
	var out DetailedParticipantsResult
	if err := g.post(ctx, "/groups/participants/detailed", map[string]string{"groupJid": groupJID}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// InviteLink returns the current invite link.
func (g *GroupsClient) InviteLink(ctx context.Context, groupJID string) (*InviteLinkResult, error) {
	var out InviteLinkResult
	if err := g.post(ctx, "/groups/invitelink", map[string]string{"groupJid": groupJID}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RevokeInviteLink invalidates the current invite link and returns a new one. Admins only.
func (g *GroupsClient) RevokeInviteLink(ctx context.Context, groupJID string) (*InviteLinkResult, error) {
	var out InviteLinkResult
	if err := g.post(ctx, "/groups/invitelink/revoke", map[string]string{"groupJid": groupJID}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// InviteInfo returns the details of a group before joining: by invite code
// ([InviteCode]), full link ([InviteLink]) or an invite that arrived as a
// message ([InviteMessage]).
func (g *GroupsClient) InviteInfo(ctx context.Context, invite GroupInvite) (*GroupInfoResult, error) {
	var out GroupInfoResult
	if err := g.post(ctx, "/groups/inviteinfo", invite, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Join joins a group by invite code ([InviteCode]) or full link ([InviteLink]).
func (g *GroupsClient) Join(ctx context.Context, invite GroupInvite) (*JoinGroupResult, error) {
	body := GroupInvite{InviteCode: invite.InviteCode, Link: invite.Link}
	var out JoinGroupResult
	if err := g.post(ctx, "/groups/join", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Leave leaves the group.
func (g *GroupsClient) Leave(ctx context.Context, groupJID string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/leave", map[string]any{"groupJid": groupJID})
}

func (g *GroupsClient) op(ctx context.Context, path string, body any) (*GroupOperationResult, error) {
	var out GroupOperationResult
	if err := g.post(ctx, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetName renames the group (up to 100 characters).
func (g *GroupsClient) SetName(ctx context.Context, groupJID, name string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/name", map[string]any{"groupJid": groupJID, "name": name})
}

// SetTopic changes the group description.
func (g *GroupsClient) SetTopic(ctx context.Context, groupJID, topic string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/topic", map[string]any{"groupJid": groupJID, "topic": topic})
}

// SetPhoto sets the group photo from an http(s) URL or base64 image (with or
// without a data URI prefix).
func (g *GroupsClient) SetPhoto(ctx context.Context, groupJID, image string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/photo", map[string]any{"groupJid": groupJID, "image": image})
}

// SetPhotoMedia sets the group photo from a file uploaded with [MediaClient.Upload].
func (g *GroupsClient) SetPhotoMedia(ctx context.Context, groupJID, mediaID string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/photo", map[string]any{"groupJid": groupJID, "mediaId": mediaID})
}

// RemovePhoto removes the group photo.
func (g *GroupsClient) RemovePhoto(ctx context.Context, groupJID string) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/photo/remove", map[string]any{"groupJid": groupJID})
}

// SetAnnounce true: only admins send messages.
func (g *GroupsClient) SetAnnounce(ctx context.Context, groupJID string, announce bool) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/announce", map[string]any{"groupJid": groupJID, "announce": announce})
}

// SetLocked true: only admins edit name, description and photo.
func (g *GroupsClient) SetLocked(ctx context.Context, groupJID string, locked bool) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/locked", map[string]any{"groupJid": groupJID, "locked": locked})
}

// SetEphemeral sets disappearing messages: [Ephemeral24Hours], [Ephemeral7Days],
// [Ephemeral90Days] or [EphemeralOff].
func (g *GroupsClient) SetEphemeral(ctx context.Context, groupJID string, expiration Ephemeral) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/ephemeral", map[string]any{"groupJid": groupJID, "expiration": int(expiration)})
}

// SendInvite sends the group invite card to each number. Admins only;
// per-number failures go in Failed.
func (g *GroupsClient) SendInvite(ctx context.Context, p SendGroupInviteParams) (*SendGroupInviteResult, error) {
	var out SendGroupInviteResult
	if err := g.post(ctx, "/groups/send-invite", p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// JoinRequests lists the pending join requests (needs join approval on). Admins only.
func (g *GroupsClient) JoinRequests(ctx context.Context, groupJID string) ([]GroupJoinRequest, error) {
	var out struct {
		Requests []GroupJoinRequest `json:"requests"`
	}
	if err := g.post(ctx, "/groups/join-requests", map[string]string{"groupJid": groupJID}, &out); err != nil {
		return nil, err
	}
	if out.Requests == nil {
		return []GroupJoinRequest{}, nil
	}
	return out.Requests, nil
}

// UpdateJoinRequests approves or rejects join requests. Admins only.
func (g *GroupsClient) UpdateJoinRequests(ctx context.Context, p UpdateJoinRequestsParams) ([]UpdatedParticipant, error) {
	var out struct {
		Updated []UpdatedParticipant `json:"updated"`
	}
	if err := g.post(ctx, "/groups/join-requests/update", p, &out); err != nil {
		return nil, err
	}
	if out.Updated == nil {
		return []UpdatedParticipant{}, nil
	}
	return out.Updated, nil
}

// SetJoinApproval true: people using the invite link wait for approval. Admins only.
func (g *GroupsClient) SetJoinApproval(ctx context.Context, groupJID string, enabled bool) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/settings/join-approval", map[string]any{"groupJid": groupJID, "enabled": enabled})
}

// SetMemberAddMode sets who can add members: [MemberAddAdmins] or [MemberAddAll]. Admins only.
func (g *GroupsClient) SetMemberAddMode(ctx context.Context, groupJID string, mode MemberAddMode) (*GroupOperationResult, error) {
	return g.op(ctx, "/groups/settings/member-add-mode", map[string]any{"groupJid": groupJID, "mode": string(mode)})
}
