package users

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type Handler struct {
	repo Repository
}

func RegisterAPI(api huma.API, repo Repository) {
	h := &Handler{repo: repo}

	huma.Get(api, "/v1/users", h.list, func(op *huma.Operation) {
		op.OperationID = "listUsers"
		op.Tags = []string{"Users"}
		op.Summary = "List users"
		op.Description = "Returns users ordered by creation time. Tenant filtering will be added with auth/tenancy middleware."
	})

	huma.Post(api, "/v1/users", h.create, func(op *huma.Operation) {
		op.OperationID = "createUser"
		op.Tags = []string{"Users"}
		op.Summary = "Create user"
		op.Description = "Creates a CRM user. Database migration must be generated and applied before using this endpoint."
		op.DefaultStatus = http.StatusCreated
		op.Errors = []int{http.StatusConflict, http.StatusServiceUnavailable}
	})

	huma.Get(api, "/v1/users/{id}", h.getByID, func(op *huma.Operation) {
		op.OperationID = "getUserByID"
		op.Tags = []string{"Users"}
		op.Summary = "Get user by ID"
		op.Description = "Returns one user by UUID."
		op.Errors = []int{http.StatusNotFound, http.StatusServiceUnavailable}
	})
}

type listUsersInput struct {
	Limit  int `query:"limit" minimum:"1" maximum:"100" default:"50" doc:"Maximum number of users to return."`
	Offset int `query:"offset" minimum:"0" default:"0" doc:"Pagination offset."`
}

type listUsersOutput struct {
	Body []UserResponse
}

type createUserInput struct {
	Body CreateUserRequest
}

type createUserOutput struct {
	Status int `status:"201"`
	Body   UserResponse
}

type getUserInput struct {
	ID string `path:"id" doc:"User UUID."`
}

type getUserOutput struct {
	Body UserResponse
}

type CreateUserRequest struct {
	TenantID *uuid.UUID `json:"tenant_id,omitempty" doc:"Tenant UUID. Temporary nullable until tenancy module is introduced."`
	Email    string     `json:"email" format:"email" maxLength:"320" doc:"Unique user email."`
	FullName string     `json:"full_name" minLength:"1" maxLength:"160" doc:"Human-readable user name."`
	Role     UserRole   `json:"role,omitempty" enum:"owner,manager,mechanic,accountant" doc:"User role inside CRM."`
}

type UserResponse struct {
	ID        uuid.UUID  `json:"id" doc:"User UUID."`
	TenantID  *uuid.UUID `json:"tenant_id,omitempty" doc:"Tenant UUID."`
	Email     string     `json:"email" doc:"User email."`
	FullName  string     `json:"full_name" doc:"Human-readable user name."`
	Role      UserRole   `json:"role" doc:"User role."`
	Status    UserStatus `json:"status" doc:"User status."`
	CreatedAt time.Time  `json:"created_at" doc:"Creation timestamp."`
	UpdatedAt time.Time  `json:"updated_at" doc:"Last update timestamp."`
}

func (h *Handler) list(ctx context.Context, input *listUsersInput) (*listUsersOutput, error) {
	if h.repo == nil {
		return nil, huma.Error503ServiceUnavailable("users repository is not configured")
	}
	items, err := h.repo.List(ctx, ListFilter{Limit: input.Limit, Offset: input.Offset})
	if err != nil {
		return nil, err
	}
	out := &listUsersOutput{Body: make([]UserResponse, 0, len(items))}
	for i := range items {
		out.Body = append(out.Body, mapUser(items[i]))
	}
	return out, nil
}

func (h *Handler) create(ctx context.Context, input *createUserInput) (*createUserOutput, error) {
	if h.repo == nil {
		return nil, huma.Error503ServiceUnavailable("users repository is not configured")
	}
	user, err := newUserFromRequest(input.Body)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	created, err := h.repo.Create(ctx, user)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) {
			return nil, huma.Error409Conflict("user email already exists")
		}
		return nil, err
	}
	return &createUserOutput{Status: http.StatusCreated, Body: mapUser(*created)}, nil
}

func (h *Handler) getByID(ctx context.Context, input *getUserInput) (*getUserOutput, error) {
	if h.repo == nil {
		return nil, huma.Error503ServiceUnavailable("users repository is not configured")
	}
	id, err := uuid.Parse(input.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("invalid user id")
	}
	user, err := h.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, huma.Error404NotFound("user not found")
		}
		return nil, err
	}
	return &getUserOutput{Body: mapUser(*user)}, nil
}

func newUserFromRequest(req CreateUserRequest) (*User, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		return nil, errors.New("email is required")
	}
	fullName := strings.TrimSpace(req.FullName)
	if fullName == "" {
		return nil, errors.New("full_name is required")
	}
	role := req.Role
	if role == "" {
		role = UserRoleOwner
	}
	if !validRole(role) {
		return nil, errors.New("role is invalid")
	}
	return &User{
		TenantID: req.TenantID,
		Email:    email,
		FullName: fullName,
		Role:     role,
		Status:   UserStatusActive,
	}, nil
}

func validRole(role UserRole) bool {
	switch role {
	case UserRoleOwner, UserRoleManager, UserRoleMechanic, UserRoleAccountant:
		return true
	default:
		return false
	}
}

func mapUser(user User) UserResponse {
	return UserResponse{
		ID:        user.ID,
		TenantID:  user.TenantID,
		Email:     user.Email,
		FullName:  user.FullName,
		Role:      user.Role,
		Status:    user.Status,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}
