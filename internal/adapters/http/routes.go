package httpapi

import "github.com/gofiber/fiber/v3"

func RegisterRoutes(app *fiber.App, handlers *Handlers) {
	api := app.Group("/api/v1")
	api.Post("/wallets", handlers.CreateWallet)
	api.Post("/wallets/transfer", handlers.Transfer)
	api.Post("/wallets/:id/topup", handlers.TopUp)
	api.Post("/wallets/:id/pay", handlers.Pay)
	api.Post("/wallets/:id/suspend", handlers.Suspend)
	api.Post("/wallets/:id/unsuspend", handlers.Unsuspend)
	api.Get("/wallets/:id/ledger", handlers.ListLedger)
	api.Get("/wallets/:id", handlers.GetWallet)
}
