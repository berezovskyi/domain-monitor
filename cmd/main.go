package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/berezovskyi/domain-monitor/configuration"
	"github.com/berezovskyi/domain-monitor/handlers"
	"github.com/berezovskyi/domain-monitor/service"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func main() {
	// setup the data directory which is passed in via a program argument
	dataDirectory := flag.String("data-dir", "./data", "Directory to store configuration and cache files")
	flag.Parse()

	// output the data directory to log and validate it
	log.Println("📁 Data directory set to", *dataDirectory)
	validateDirectory(*dataDirectory)

	// setup the configuration directory
	configDirectory := configuration.ConfigDirectory{DataDir: *dataDirectory}

	log.Println("⤴️ Loading configuration and cache files...")

	// read the app configuration
	config := configDirectory.ReadAppConfig()
	// configure the SMTP mailer
	var _mailer *service.MailerService = nil
	// provide some sanity log messages, to confirm the alert and mailer settings
	if config.Config.Alerts.SendAlerts {
		if !config.Config.SMTP.Enabled {
			log.Println("❌ Email notifications are disabled")
		} else if len(config.Config.SMTP.Host) == 0 || config.Config.SMTP.Host == "smtp.example.com" {
			log.Println("❌ SMTP is not configured")
			config.Config.SMTP.Enabled = false
		} else {
			_mailer = service.NewMailerService(config.Config.SMTP)
			log.Printf("📧 Alerts configured to be sent to %s", config.Config.Alerts.Admin)
		}
	} else {
		log.Println("📵 Alerts are disabled")
	}
	// for sanity, log the cache refresh interval parsed from the configuration
	log.Printf("📆 WHOIS cache refresh interval set to %s", configuration.WhoisRefreshInterval)

	// read the domain configuration
	domains := configDirectory.ReadDomains()
	log.Printf("📄 Loaded %d domains from domain list", len(domains.DomainFile.Domains))

	// read the WHOIS cache
	whoisCache := configDirectory.ReadWhoisCache()
	log.Printf("📄 Found %d cached whois entries", len(whoisCache.FileContents.Entries))

	// initialize the web server
	app := echo.New()

	// tell it we will provide custom error pages
	app.HTTPErrorHandler = handlers.CustomHTTPErrorHandler

	// tell it about the static asset directories
	app.Static("/", "assets")
	// use the logger middleware
	app.Use(middleware.Logger())

	// set up our routes
	handlers.SetupRoutes(app, config.Config.App.ShowConfiguration)
	handlers.SetupConfigRoutes(app, config)
	handlers.SetupDomainRoutes(app, domains, config.Config.App.ShowConfiguration)

	// if the mailer was configured, add the routes
	if _mailer != nil {
		handlers.SetupMailerRoutes(app, _mailer, config.Config.Alerts.Admin)
	}

	// Setup whois routes
	_whoisService := service.NewWhoisService(whoisCache)
	handlers.SetupWhoisRoutes(app, _whoisService)

	// Connect scheduler for whois cache updates. First delay is after 5 seconds, then every (configured amount) of hours
	// Does not automatically update the interval if the config changes, so a server reset is required to change the interval
	time.AfterFunc(5*time.Second, func() {
		if !config.Config.App.AutomateWHOISRefresh {
			log.Println("🚫 WHOIS cache refresh is disabled by configuration. (Check `automateWHOISRefresh` in config.yaml)")
			return
		}

		whoisRefreshOnSchedule(_whoisService, domains, configuration.WhoisRefreshInterval)
		log.Printf("📆 Scheduler running WHOIS expiration checks every %s", configuration.WhoisRefreshInterval)
	})

	// Connect scheduler for domain expiration checks. First delay is after 60 seconds, then every (configured amount) of hours
	// Does not automatically update the interval if the config changes, so a server reset is required to change the interval
	// This uses the WhoisRefreshInterval as the interval for the domain expiration checks
	time.AfterFunc(60*time.Second, func() {
		domainExpirationCheckOnSchedule(_whoisService, domains, _mailer, config.Config.Alerts, configuration.WhoisRefreshInterval)
		log.Printf("📆 Scheduler running domain expiration checks every %s", configuration.WhoisRefreshInterval)
	})

	// Start server on configured port
	app.Logger.Fatal(app.Start(":" + fmt.Sprint(config.Config.App.Port)))
}

// When called on schedule, check for domain expirations in the WHOIS cache and send mail
func domainExpirationCheckOnSchedule(whoisService *service.ServicesWhois, domains configuration.DomainConfiguration, mailer *service.MailerService, alerts configuration.AlertsConfiguration, interval time.Duration) {
	if mailer == nil {
		log.Println("🚫 No mailer configured, canceling domain expiration checks.")
		return
	}
	whoisService.CheckAlerts(domains, alerts, mailer)
	time.AfterFunc(interval, func() { domainExpirationCheckOnSchedule(whoisService, domains, mailer, alerts, interval) })
}

func whoisRefreshOnSchedule(whoisService *service.ServicesWhois, domains configuration.DomainConfiguration, interval time.Duration) {
	log.Println("🔄 Refreshing WHOIS cache")
	whoisService.RefreshWithDomains(domains)
	time.AfterFunc(interval, func() { whoisRefreshOnSchedule(whoisService, domains, interval) })
}

// Validate a given directory exists, and create it if it doesn't.
func validateDirectory(path string) {
	_, err := os.Stat(path)
	if err == nil {
		log.Println("📂 Data directory exists")
		return
	}
	if os.IsNotExist(err) {
		log.Println("🛠️ Data directory does not exist, creating...")
		err := os.MkdirAll(path, os.ModePerm)
		if err != nil {
			log.Fatalf("❌ Failed to create data directory: %s", err)
			return
		}
		log.Println("📂 Data directory created")
		_, err = os.Stat(path)
		if err == nil {
			log.Println("📂 Data directory exists")
			return
		}
		log.Fatalf("❌ Failed to validate data directory: %s", err)
	}
	log.Fatalf("❌ Failed to validate data directory: %s", err)
}
