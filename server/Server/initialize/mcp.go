package initialize

import (
	"FCSoftRealTimeMES/Server/global"
	mcpTool "FCSoftRealTimeMES/Server/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func McpRun() *server.SSEServer {
	config := global.CONFIG.MCP

	s := server.NewMCPServer(
		config.Name,
		config.Version,
	)

	global.McpSERVER = s

	mcpTool.RegisterAllTools(s)

	return server.NewSSEServer(s,
		server.WithSSEEndpoint(config.SSEPath),
		server.WithMessageEndpoint(config.MessagePath),
		server.WithBaseURL(config.UrlPrefix))
}
