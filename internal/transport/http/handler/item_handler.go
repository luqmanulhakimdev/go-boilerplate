package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"go-template/internal/service"
	"go-template/pkg/apperror"
	"go-template/pkg/helper"
	"go-template/pkg/response"
)

// ItemHandler handles CRUD endpoints for items and external API integration.
type ItemHandler struct {
	itemSvc service.ItemService
}

// NewItemHandler constructs a new ItemHandler.
func NewItemHandler(itemSvc service.ItemService) *ItemHandler {
	return &ItemHandler{itemSvc: itemSvc}
}

// Create handles POST /api/v1/items
func (h *ItemHandler) Create(c *gin.Context) {
	var req service.CreateItemInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, err)
		return
	}

	item, err := h.itemSvc.Create(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, "item created successfully", item)
}

// List handles GET /api/v1/items
func (h *ItemHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	search := c.Query("search")
	status := c.Query("status")

	items, meta, err := h.itemSvc.List(c.Request.Context(), search, status, helper.Pagination{
		Page:    page,
		PerPage: perPage,
	})
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Paginated(c, "items fetched", items, meta)
}

// GetByID handles GET /api/v1/items/:id
func (h *ItemHandler) GetByID(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Error(c, apperror.BadRequest("item id is required"))
		return
	}

	item, err := h.itemSvc.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, "item fetched", item)
}

// Update handles PUT /api/v1/items/:id
func (h *ItemHandler) Update(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Error(c, apperror.BadRequest("item id is required"))
		return
	}

	var req service.UpdateItemInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, err)
		return
	}

	item, err := h.itemSvc.Update(c.Request.Context(), id, req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, "item updated successfully", item)
}

// Delete handles DELETE /api/v1/items/:id
func (h *ItemHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Error(c, apperror.BadRequest("item id is required"))
		return
	}

	if err := h.itemSvc.Delete(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, "item deleted successfully", nil)
}

// ExternalPost handles GET /api/v1/integrations/posts/:id
func (h *ItemHandler) ExternalPost(c *gin.Context) {
	rawID := c.Param("id")
	id, err := strconv.Atoi(rawID)
	if err != nil || id <= 0 {
		response.Error(c, apperror.BadRequest("external post id must be a positive integer"))
		return
	}

	post, err := h.itemSvc.FetchExternalReference(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, "external post fetched", post)
}
