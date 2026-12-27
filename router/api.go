package router

import (
	"github.com/songquanpeng/one-api/controller"
	"github.com/songquanpeng/one-api/middleware"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func SetApiRouter(router *gin.Engine) {
	apiRouter := router.Group("/api")
	apiRouter.Use(gzip.Gzip(gzip.DefaultCompression))
	apiRouter.Use(middleware.GlobalAPIRateLimit())
	apiRouter.Use(middleware.AgentAuth())
	{
		apiRouter.GET("/status", controller.GetStatus)
		apiRouter.POST("/auth/verify", controller.AuthVerify)
		apiRouter.GET("/models", middleware.UserAuth(), controller.DashboardListModels)
		apiRouter.GET("/notice", controller.GetNotice)
		apiRouter.GET("/about", controller.GetAbout)
		apiRouter.GET("/home_page_content", controller.GetHomePageContent)
		optionRoute := apiRouter.Group("/option")
		optionRoute.Use(middleware.RootAuth())
		{
			optionRoute.GET("/", controller.GetOptions)
			optionRoute.PUT("/", controller.UpdateOption)
		}
		virtualModelRoute := apiRouter.Group("/virtual-model")
		virtualModelRoute.Use(middleware.AdminAuth())
		virtualModelRoute.GET("/", controller.GetVirtualModels)
		virtualModelRoute.PUT("/", controller.SaveVirtualModels)
		virtualModelRoute.POST("/probe", controller.ProbeVirtualModel)
		channelRoute := apiRouter.Group("/channel")
		channelRoute.Use(middleware.AdminAuth())
		{
			channelRoute.GET("/", controller.GetAllChannels)
			channelRoute.GET("/search", controller.SearchChannels)
			channelRoute.GET("/models", controller.ListAllModels)
			channelRoute.GET("/:id", controller.GetChannel)
			channelRoute.GET("/test", controller.TestChannels)
			channelRoute.GET("/test/:id", controller.TestChannel)
			channelRoute.POST("/discover/:id", controller.DiscoverChannelModels)
			channelRoute.POST("/probe/:id", controller.ProbeChannel)
			channelRoute.GET("/update_balance", controller.UpdateAllChannelsBalance)
			channelRoute.GET("/update_balance/:id", controller.UpdateChannelBalance)
			channelRoute.POST("/", controller.AddChannel)
			channelRoute.PUT("/", controller.UpdateChannel)
			channelRoute.DELETE("/disabled", controller.DeleteDisabledChannel)
			channelRoute.DELETE("/:id", controller.DeleteChannel)
		}
		logRoute := apiRouter.Group("/log")
		logRoute.Use(middleware.AdminAuth())
		logRoute.GET("/", controller.GetAllLogs)
		logRoute.DELETE("/", controller.DeleteHistoryLogs)
		logRoute.GET("/stat", controller.GetLogsStat)
		logRoute.GET("/search", controller.SearchAllLogs)
		groupRoute := apiRouter.Group("/group")
		groupRoute.Use(middleware.AdminAuth())
		{
			groupRoute.GET("/", controller.GetGroups)
		}
		userRoute := apiRouter.Group("/user")
		userRoute.Use(middleware.UserAuth())
		{
			userRoute.GET("/dashboard", controller.GetUserDashboard)
		}
	}
}
