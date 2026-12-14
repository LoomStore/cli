package cli

import (
	"fmt"
	"loomstorecli/internal/catalog"
	"net/http"
)

func FriendlyError(command string, err error) string {
	message := "Something went wrong :-("
	switch command {
	case "search":
		if catalog.StatusIs(err, http.StatusNotFound) {
			message = "Couldn't load the LoomStore catalog :-("
		} else {
			message = "Couldn't finish the search :-("
		}
	case "download":
		message = "Couldn't download the add-on :-("
	case "outdated":
		message = "Couldn't finish checking your add-ons :-("
	case "update-telegram", "rollback-telegram":
		message = "Couldn't finish changing your Telegram version :-("
	case "install":
		message = "Couldn't finish setting up LoomStore CLI :-("
	}
	return fmt.Sprintf("%s\nDetails: %v", message, err)
}
