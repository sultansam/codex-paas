package httpserver

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"paas-indonesia/apps/api/internal/store"
)

type createDomainRequest struct {
	ApplicationID    *string `json:"application_id"`
	Domain           string  `json:"domain"`
	ValidationMethod string  `json:"validation_method"`
}

func (s *Server) listDomains(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	limit := parseLimit(r, 20, 100)

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	domains, err := s.store.ListDomains(r.Context(), projectID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DOMAINS_LIST_FAILED", "Could not list domains", nil)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": domains,
		"pagination": envelope{
			"limit":       limit,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
}

func (s *Server) createDomain(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	var req createDomainRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateCreateDomain(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	if req.ApplicationID != nil {
		if _, err := s.store.GetApplication(r.Context(), projectID, *req.ApplicationID); err != nil {
			writeApplicationError(w, err)
			return
		}
	}

	domain, err := s.store.CreateDomain(r.Context(), store.CreateDomainParams{
		ProjectID:        projectID,
		ApplicationID:    req.ApplicationID,
		Domain:           req.Domain,
		ValidationMethod: req.ValidationMethod,
		ValidationToken:  validationTokenFor(req.Domain),
	})
	if err != nil {
		writeDomainCreateError(w, err)
		return
	}

	writeData(w, http.StatusCreated, domain)
}

func (s *Server) verifyDomain(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	domainID := r.PathValue("domain_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	domain, err := s.store.VerifyDomain(r.Context(), projectID, domainID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeData(w, http.StatusOK, domain)
}

func (s *Server) deleteDomain(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	domainID := r.PathValue("domain_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	if err := s.store.DeleteDomain(r.Context(), projectID, domainID); err != nil {
		writeDomainError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (req *createDomainRequest) normalize() {
	req.Domain = strings.TrimSpace(strings.ToLower(req.Domain))
	req.ValidationMethod = strings.TrimSpace(strings.ToLower(req.ValidationMethod))
	req.ApplicationID = trimStringPtr(req.ApplicationID)
	if req.ValidationMethod == "" {
		req.ValidationMethod = "dns"
	}
}

func validateCreateDomain(req createDomainRequest) error {
	if len(req.Domain) < 4 || len(req.Domain) > 255 {
		return errors.New("domain must be between 4 and 255 characters")
	}
	if strings.Contains(req.Domain, "://") || strings.ContainsAny(req.Domain, "/?#") {
		return errors.New("domain must be a hostname without protocol or path")
	}
	labels := strings.Split(req.Domain, ".")
	if len(labels) < 2 {
		return errors.New("domain must include a public suffix")
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return errors.New("domain labels must be between 1 and 63 characters")
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return errors.New("domain labels cannot start or end with hyphen")
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
				return errors.New("domain can only contain letters, numbers, dots, and hyphens")
			}
		}
	}
	if req.ValidationMethod != "dns" && req.ValidationMethod != "file" {
		return errors.New("validation_method must be dns or file")
	}
	return nil
}

func validationTokenFor(domain string) *string {
	token := "paas-id-verify-" + strings.ReplaceAll(domain, ".", "-")
	return &token
}

func writeDomainCreateError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		writeError(w, http.StatusConflict, "DOMAIN_ALREADY_EXISTS", "Domain already exists", nil)
		return
	}
	writeDomainError(w, err)
}

func writeDomainError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "DOMAIN_NOT_FOUND", "Domain was not found", nil)
		return
	}
	writeError(w, http.StatusInternalServerError, "DOMAIN_OPERATION_FAILED", "Domain operation failed", nil)
}
