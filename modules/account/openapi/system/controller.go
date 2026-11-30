package system

import (
	"github.com/gin-gonic/gin"
	"github.com/gomooth/pkg/http/restful"

	"server-api/modules/account/internal/helper"
	svc "server-api/modules/account/internal/service/openapi/system"
)

type Controller struct{}

func (c *Controller) CurrentTime(ctx *gin.Context) {
	rru := restful.NewResponse(ctx)
	res, err := new(svc.Service).CurrentTime(ctx)
	if err != nil {
		rru.WithError(err)
		return
	}
	rru.Retrieve(res)
}

func (c *Controller) Sign(ctx *gin.Context) {
	rru := restful.NewResponse(ctx)

	h, err := helper.ParseHeader(ctx)
	if err != nil {
		rru.WithError(err)
		return
	}

	res, err := new(svc.Service).Sign(ctx, h)
	if err != nil {
		rru.WithError(err)
		return
	}
	rru.Retrieve(res)
}
