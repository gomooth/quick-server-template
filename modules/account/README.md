# account 用户·角色·权限模块

ecode: 5xxx

模板自带模块（登录/用户/权限，开箱必备）。ecode 号段 5xxx（spec §9.4）；
历史遗留的 OpenAPI 1xxx 码（`internal/ecode/vars.go`）随 openapi 面迁移保留，不参与段分配。

- 面包：`userapi/` `adminapi/` `openapi/`
- 能力包：`internal/service/{userauth,adminauth,adminfile,adminuser,openapisystem}`
- 模块私有：`internal/{model,dao,cache,attr,filter,ecode,helper,middleware}`
- 对外契约：`facade.go`（用户简要信息、角色常量与判断）
