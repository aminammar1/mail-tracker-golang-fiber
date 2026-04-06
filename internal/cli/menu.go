package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/gofiber/fiber/v2"

	"mailtruck/internal/app"
	"mailtruck/internal/config"
	"mailtruck/internal/model"
	"mailtruck/internal/service"
)

const (
	appTitle   = "Mail Tracker GO Fiber"
	appAuthor  = "Amine Ammar"
	appVersion = "v1.0.0"
)

var (
	formTheme   = huh.ThemeCatppuccin()
	bannerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true)
	titleStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("31")).Padding(0, 1).Bold(true)
	cardStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(1, 2)
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	goodStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	badStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
)

type localServer struct {
	app     *fiber.App
	running bool
}

type action string

const (
	actionStartServer action = "start_server"
	actionCreateDraft action = "create_draft"
	actionSendDraft   action = "send_draft"
	actionCreateSend  action = "create_send"
	actionList        action = "list"
	actionStats       action = "stats"
	actionSimulate    action = "simulate"
	actionNotes       action = "notes"
	actionExit        action = "exit"
)

type bodyFilePreview struct {
	Path       string
	Characters int
	Lines      int
	HTMLBytes  int
	Preview    string
}

var errComposeCanceled = errors.New("compose canceled")

func Run(cfg config.Config, tracker *service.TrackerService) error {
	server := &localServer{}

	for {
		clearScreen()
		renderDashboard(cfg, tracker, server.running)

		selected, err := chooseAction()
		if err != nil {
			return err
		}

		renderActionScreen(actionLabel(selected))

		switch selected {
		case actionStartServer:
			if err := server.start(cfg, tracker); err != nil {
				printError(err)
			} else {
				fmt.Println(cardStyle.Render(goodStyle.Render("Tracking server is live") + "\n\n" +
					fmt.Sprintf("Bind address: %s\nPublic base URL: %s", cfg.ServerAddress, cfg.BaseURL)))
			}
		case actionCreateDraft:
			if err := createMessage(tracker, false); err != nil {
				printError(err)
			}
		case actionSendDraft:
			if err := sendExistingDraft(tracker); err != nil {
				printError(err)
			}
		case actionCreateSend:
			if err := createMessage(tracker, true); err != nil {
				printError(err)
			}
		case actionList:
			printMessages(tracker.ListMessages())
		case actionStats:
			if err := showMessageStats(tracker); err != nil {
				printError(err)
			}
		case actionSimulate:
			if err := simulateOpen(cfg.BaseURL, tracker); err != nil {
				printError(err)
			}
		case actionNotes:
			showTrackingNotes(cfg)
		case actionExit:
			if err := server.stop(); err != nil {
				return err
			}
			return nil
		}

		if err := pause(); err != nil {
			return err
		}
	}
}

func chooseAction() (action, error) {
	var selected action
	err := huh.NewSelect[action]().
		Title("Choose what you want to do").
		Options(
			huh.NewOption("Launch tracking server", actionStartServer),
			huh.NewOption("Write draft only", actionCreateDraft),
			huh.NewOption("Send existing draft", actionSendDraft),
			huh.NewOption("Compose and send now", actionCreateSend),
			huh.NewOption("Browse saved messages", actionList),
			huh.NewOption("Inspect tracking stats", actionStats),
			huh.NewOption("Simulate tracking pixel", actionSimulate),
			huh.NewOption("Read usage notes", actionNotes),
			huh.NewOption("Quit", actionExit),
		).
		Value(&selected).
		WithTheme(formTheme).
		Run()
	return selected, err
}

func (s *localServer) start(cfg config.Config, tracker *service.TrackerService) error {
	if s.running {
		return nil
	}

	s.app = app.NewHTTPServer(cfg, tracker)
	s.running = true

	go func() {
		if err := s.app.Listen(cfg.ServerAddress); err != nil && s.running {
			s.running = false
		}
	}()

	time.Sleep(300 * time.Millisecond)
	return nil
}

func (s *localServer) stop() error {
	if !s.running || s.app == nil {
		return nil
	}

	s.running = false
	return s.app.Shutdown()
}

func createMessage(tracker *service.TrackerService, sendNow bool) error {
	input, err := collectMessageInput(sendNow)
	if err != nil {
		if errors.Is(err, errComposeCanceled) {
			renderActionScreen(actionLabel(map[bool]action{true: actionCreateSend, false: actionCreateDraft}[sendNow]))
			fmt.Println(cardStyle.Render(warnStyle.Render("Compose canceled") + "\n\nNo message was saved or sent."))
			return nil
		}
		return err
	}

	renderActionScreen(actionLabel(map[bool]action{true: actionCreateSend, false: actionCreateDraft}[sendNow]))

	input.SendNow = sendNow
	message, err := tracker.CreateMessage(input)
	if err != nil {
		return err
	}

	printMessageSummary(message)
	if !sendNow {
		fmt.Println()
		fmt.Println(mutedStyle.Render("Draft saved. Use 'Send existing draft' whenever you are ready to deliver it."))
	}

	return nil
}

func sendExistingDraft(tracker *service.TrackerService) error {
	messageID, err := chooseMessageID(tracker)
	if err != nil {
		return err
	}

	renderActionScreen(actionLabel(actionSendDraft))

	message, err := tracker.SendDraft(messageID)
	if err != nil {
		return err
	}

	printMessageSummary(message)
	return nil
}

func collectMessageInput(sendNow bool) (service.CreateMessageInput, error) {
	var senderName string = "Mail Tracker"
	var subject string
	var recipientsRaw string
	var bodySource string
	var bodyHTML string
	var bodyPath string

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Sender name").Placeholder("Mail Tracker").Value(&senderName),
			huh.NewInput().Title("Email subject").Placeholder("Follow up from Mail Tracker").Value(&subject).Validate(requiredField),
			huh.NewInput().Title("Recipients").Description("Separate multiple emails with commas").Placeholder("alice@example.com, bob@example.com").Value(&recipientsRaw).Validate(requiredField),
			huh.NewSelect[string]().
				Title("Message source").
				Options(
					huh.NewOption("Write in terminal", "terminal"),
					huh.NewOption("Load from text file", "file"),
				).
				Value(&bodySource),
		),
	).WithTheme(formTheme)
	if err := form.Run(); err != nil {
		return service.CreateMessageInput{}, err
	}

	switch bodySource {
	case "file":
		fileForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Text file path").
					Description("Example: D:\\letters\\followup.txt").
					Placeholder("D:\\path\\message.txt").
					Value(&bodyPath).
					Validate(requiredField),
			),
		).WithTheme(formTheme)
		if err := fileForm.Run(); err != nil {
			return service.CreateMessageInput{}, err
		}

		loadedBody, err := loadBodyFromFile(bodyPath)
		if err != nil {
			return service.CreateMessageInput{}, err
		}
		renderActionScreen("File Preview")
		printBodyFilePreview(buildBodyFilePreview(bodyPath, loadedBody))
		ok, err := confirmPreview(sendNow)
		if err != nil {
			return service.CreateMessageInput{}, err
		}
		if !ok {
			return service.CreateMessageInput{}, errComposeCanceled
		}
		bodyHTML = loadedBody
	default:
		bodyHTML = "<p>Hello from Mail Tracker.</p>"
		bodyForm := huh.NewForm(
			huh.NewGroup(
				huh.NewText().
					Title("Message body").
					Description("HTML or plain text").
					Value(&bodyHTML).
					Validate(requiredField),
			),
		).WithTheme(formTheme)
		if err := bodyForm.Run(); err != nil {
			return service.CreateMessageInput{}, err
		}
	}

	return service.CreateMessageInput{
		SenderName: senderName,
		Subject:    subject,
		BodyHTML:   bodyHTML,
		Recipients: splitRecipients(recipientsRaw),
	}, nil
}

func printMessages(messages []model.Message) {
	if len(messages) == 0 {
		fmt.Println(cardStyle.Render(mutedStyle.Render("No saved messages yet.")))
		return
	}

	for _, message := range messages {
		totalOpens := 0
		for _, recipient := range message.Recipients {
			totalOpens += recipient.Opens
		}

		content := strings.Join([]string{
			renderField("Subject", message.Subject),
			renderField("Status", strings.ToUpper(string(message.Status))),
			renderField("Visible To", strings.Join(message.VisibleTo, ", ")),
			renderField("Recipients", fmt.Sprintf("%d", len(message.Recipients))),
			renderField("Tracked Opens", fmt.Sprintf("%d", totalOpens)),
			renderField("Created", formatExactTime(message.CreatedAt)),
			renderField("Sent", formatOptionalTime(message.SentAt)),
			renderField("Message ID", message.ID),
		}, "\n")
		fmt.Println(cardStyle.Render(content))
		fmt.Println()
	}
}

func showMessageStats(tracker *service.TrackerService) error {
	messageID, err := chooseMessageID(tracker)
	if err != nil {
		return err
	}

	renderActionScreen(actionLabel(actionStats))

	message, err := tracker.GetMessage(messageID)
	if err != nil {
		return err
	}

	fmt.Println(cardStyle.Render(strings.Join([]string{
		renderField("Subject", message.Subject),
		renderField("Status", strings.ToUpper(string(message.Status))),
		renderField("Visible To", strings.Join(message.VisibleTo, ", ")),
		renderField("Created", formatExactTime(message.CreatedAt)),
		renderField("Sent", formatOptionalTime(message.SentAt)),
		renderField("Message ID", message.ID),
	}, "\n")))
	fmt.Println()

	for _, recipient := range message.Recipients {
		firstOpen := "-"
		lastOpen := "-"
		if recipient.FirstOpenedAt != nil {
			firstOpen = formatExactTime(*recipient.FirstOpenedAt)
		}
		if recipient.LastOpenedAt != nil {
			lastOpen = formatExactTime(*recipient.LastOpenedAt)
		}

		var builder strings.Builder
		builder.WriteString(strings.Join([]string{
			renderField("Recipient", recipient.Email),
			renderField("Recipient ID", recipient.ID),
			renderField("Open Count", fmt.Sprintf("%d", recipient.Opens)),
			renderField("First Open", firstOpen),
			renderField("Last Open", lastOpen),
		}, "\n"))

		if len(recipient.OpenEvents) == 0 {
			builder.WriteString("\n\nNo open events captured yet.")
		} else {
			builder.WriteString("\n\nOpen events:\n")
			for _, event := range recipient.OpenEvents {
				builder.WriteString(fmt.Sprintf("- %s | device=%s | client=%s | country=%s | ip=%s\n",
					formatExactTime(event.OpenedAt),
					safeValue(event.Device),
					safeValue(event.Client),
					safeValue(event.Country),
					safeValue(event.IPAddress),
				))
			}
		}

		fmt.Println(cardStyle.Render(strings.TrimSpace(builder.String())))
		fmt.Println()
	}

	return nil
}

func simulateOpen(baseURL string, tracker *service.TrackerService) error {
	messageID, err := chooseMessageID(tracker)
	if err != nil {
		return err
	}

	message, err := tracker.GetMessage(messageID)
	if err != nil {
		return err
	}
	if len(message.Recipients) == 0 {
		return fmt.Errorf("message %s has no recipients", message.ID)
	}

	selectedRecipient, err := chooseRecipient(message)
	if err != nil {
		return err
	}

	renderActionScreen(actionLabel(actionSimulate))

	requestURL := selectedRecipient.TrackingURL
	if requestURL == "" {
		requestURL = strings.TrimRight(baseURL, "/") + fmt.Sprintf("/t/%s/pixel.gif?rid=%s", message.ID, selectedRecipient.ID)
	}

	request, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "MailTracker-CLI/1.0")
	request.Header.Set("ngrok-skip-browser-warning", "1")

	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		fmt.Println(warnStyle.Render("Network request failed; writing a local simulated open event instead."))
		_, _, directErr := tracker.TrackOpen(service.TrackOpenInput{
			MessageID:   message.ID,
			RecipientID: selectedRecipient.ID,
			IPAddress:   "127.0.0.1",
			UserAgent:   "mailtracker-cli-simulated",
		})
		return directErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
	}()

	fmt.Println(cardStyle.Render(fmt.Sprintf("Tracking pixel requested\n\nRecipient: %s\nHTTP status: %s\nURL: %s", selectedRecipient.Email, response.Status, requestURL)))
	return nil
}

func chooseMessageID(tracker *service.TrackerService) (string, error) {
	messages := tracker.ListMessages()
	if len(messages) == 0 {
		return "", fmt.Errorf("no messages available")
	}

	options := make([]huh.Option[string], 0, len(messages))
	for _, message := range messages {
		label := fmt.Sprintf("%s | %s | %s", shortID(message.ID), strings.ToUpper(string(message.Status)), message.Subject)
		options = append(options, huh.NewOption(label, message.ID))
	}

	var messageID string
	err := huh.NewSelect[string]().
		Title("Choose a message").
		Options(options...).
		Value(&messageID).
		WithTheme(formTheme).
		Run()
	return messageID, err
}

func chooseRecipient(message model.Message) (model.Recipient, error) {
	options := make([]huh.Option[string], 0, len(message.Recipients))
	lookup := make(map[string]model.Recipient, len(message.Recipients))
	for _, recipient := range message.Recipients {
		label := fmt.Sprintf("%s | opens=%d | %s", recipient.Email, recipient.Opens, shortID(recipient.ID))
		options = append(options, huh.NewOption(label, recipient.ID))
		lookup[recipient.ID] = recipient
	}

	var recipientID string
	err := huh.NewSelect[string]().
		Title("Choose a recipient").
		Options(options...).
		Value(&recipientID).
		WithTheme(formTheme).
		Run()
	if err != nil {
		return model.Recipient{}, err
	}

	return lookup[recipientID], nil
}

func renderDashboard(cfg config.Config, tracker *service.TrackerService, serverRunning bool) {
	renderBanner()

	messages := tracker.ListMessages()
	draftCount := 0
	sentCount := 0
	totalOpens := 0
	for _, message := range messages {
		if message.Status == model.StatusSent {
			sentCount++
		} else {
			draftCount++
		}
		for _, recipient := range message.Recipients {
			totalOpens += recipient.Opens
		}
	}

	serverStatus := badStyle.Render("offline")
	if serverRunning {
		serverStatus = goodStyle.Render("running")
	}

	gmailStatus := badStyle.Render("missing")
	if cfg.GmailSMTPUser != "" && cfg.GmailAppPassword != "" {
		gmailStatus = goodStyle.Render("ready")
	}

	mongoStatus := badStyle.Render("missing URI")
	if cfg.MongoURI != "" {
		mongoStatus = goodStyle.Render("configured")
	}

	left := cardStyle.Render(fmt.Sprintf("Server: %s\nBase URL: %s\nGmail SMTP: %s\nMongo Atlas: %s", serverStatus, cfg.BaseURL, gmailStatus, mongoStatus))
	right := cardStyle.Render(fmt.Sprintf("Saved messages: %d\nDrafts: %d\nSent: %d\nTracked opens: %d", len(messages), draftCount, sentCount, totalOpens))
	fmt.Println(lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right))
	fmt.Println()

	if strings.Contains(cfg.BaseURL, "localhost") || strings.Contains(cfg.BaseURL, "127.0.0.1") {
		fmt.Println(warnStyle.Render("Localhost works only for simulation. Use a public tunnel before sending real tracked emails."))
	}
	if strings.Contains(cfg.BaseURL, "ngrok") {
		fmt.Println(warnStyle.Render("Free ngrok can block or alter browser-like traffic. Cloudflare Tunnel is the safer choice here."))
	}
	fmt.Println()
}

func showTrackingNotes(cfg config.Config) {
	lines := []string{
		"1. Start the tracking server before creating new tracked emails.",
		"2. Use a public MAILTRUCK_BASE_URL before sending to real recipients.",
		"3. If the tunnel URL changes, old emails keep the old tracking pixel.",
		"4. Gmail image proxying makes open counts approximate, not exact.",
		"5. One separate email is sent per recipient so stats stay identifiable.",
		"6. Current public base URL: " + cfg.BaseURL,
	}
	fmt.Println(cardStyle.Render(strings.Join(lines, "\n")))
}

func renderBanner() {
	banner := strings.Join([]string{
		"  __  __       _ _   _____               _               ____   ___    _____ _ _                ",
		" |  \\/  | __ _(_) | |_   _| __ __ _  ___| | _____ _ __  / ___| / _ \\  |  ___(_) |__   ___ _ __ ",
		" | |\\/| |/ _` | | |   | || '__/ _` |/ __| |/ / _ \\ '__|| |  _ | | | | | |_  | | '_ \\ / _ \\ '__|",
		" | |  | | (_| | | |   | || | | (_| | (__|   <  __/ |   | |_| || |_| | |  _| | | |_) |  __/ |   ",
		" |_|  |_|\\__,_|_|_|   |_||_|  \\__,_|\\___|_|\\_\\___|_|    \\____| \\___/  |_|   |_|_.__/ \\___|_|   ",
	}, "\n")
	fmt.Println(bannerStyle.Render(banner))
	fmt.Println(mutedStyle.Render(appTitle + "  |  author: " + appAuthor + "  |  " + appVersion))
	fmt.Println(mutedStyle.Render("Track email opens from the terminal."))
	fmt.Println()
}

func renderActionScreen(title string) {
	clearScreen()
	renderBanner()
	renderSectionTitle(title)
}

func renderSectionTitle(title string) {
	fmt.Println(titleStyle.Render(title))
	fmt.Println()
}

func printMessageSummary(message model.Message) {
	var builder strings.Builder
	builder.WriteString(goodStyle.Render("Tracked message saved"))
	builder.WriteString("\n\n")
	builder.WriteString(strings.Join([]string{
		renderField("Subject", message.Subject),
		renderField("Status", strings.ToUpper(string(message.Status))),
		renderField("Visible To", strings.Join(message.VisibleTo, ", ")),
		renderField("Message ID", message.ID),
		renderField("Recipients", fmt.Sprintf("%d", len(message.Recipients))),
	}, "\n"))
	builder.WriteString("\n\nRecipients:\n")
	for _, recipient := range message.Recipients {
		builder.WriteString(fmt.Sprintf("- %s\n  recipient id: %s\n  pixel: %s\n", recipient.Email, recipient.ID, recipient.TrackingURL))
	}
	fmt.Println(cardStyle.Render(strings.TrimSpace(builder.String())))
}

func printError(err error) {
	fmt.Println(cardStyle.Render(badStyle.Render("Action failed") + "\n\n" + err.Error()))
}

func pause() error {
	var confirm string
	return huh.NewInput().Title("Press Enter to go back to the dashboard").Value(&confirm).WithTheme(formTheme).Run()
}

func clearScreen() {
	fmt.Print("\033[H\033[2J")
}

func splitRecipients(raw string) []string {
	parts := strings.Split(raw, ",")
	recipients := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	return recipients
}

func loadBodyFromFile(path string) (string, error) {
	cleanedPath := strings.TrimSpace(path)
	cleanedPath = strings.Trim(cleanedPath, `"'`)
	content, err := os.ReadFile(filepath.Clean(cleanedPath))
	if err != nil {
		return "", fmt.Errorf("read body file: %w", err)
	}

	body := strings.TrimSpace(string(content))
	if body == "" {
		return "", fmt.Errorf("body file is empty")
	}

	return body, nil
}

func buildBodyFilePreview(path, body string) bodyFilePreview {
	lines := strings.Split(body, "\n")
	previewLines := lines
	if len(previewLines) > 8 {
		previewLines = previewLines[:8]
	}

	previewText := strings.Join(previewLines, "\n")
	if len(lines) > len(previewLines) {
		previewText += "\n..."
	}

	return bodyFilePreview{
		Path:       strings.Trim(strings.TrimSpace(path), `"'`),
		Characters: len([]rune(body)),
		Lines:      len(lines),
		HTMLBytes:  service.EstimateTrackedHTMLSize(body),
		Preview:    previewText,
	}
}

func printBodyFilePreview(preview bodyFilePreview) {
	var builder strings.Builder
	builder.WriteString(goodStyle.Render("Loaded body from file"))
	builder.WriteString("\n\n")
	builder.WriteString(strings.Join([]string{
		renderField("Path", preview.Path),
		renderField("Characters", fmt.Sprintf("%d", preview.Characters)),
		renderField("Lines", fmt.Sprintf("%d", preview.Lines)),
		renderField("Tracked HTML", fmt.Sprintf("%d bytes", preview.HTMLBytes)),
	}, "\n"))
	if preview.HTMLBytes > service.SafeTrackingHTMLLimit {
		builder.WriteString("\nWarning: this tracked email is too large for reliable hidden-pixel tracking. Shorten it or split it before sending.\n")
	} else if preview.Characters > 15000 {
		builder.WriteString("\nWarning: this message is large. Hidden-pixel tracking is safest when the tracked HTML stays well below Gmail clipping size.\n")
	}
	builder.WriteString("\nPreview:\n")
	builder.WriteString(preview.Preview)
	fmt.Println(cardStyle.Render(strings.TrimSpace(builder.String())))
	fmt.Println()
}

func safeValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func requiredField(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("this field is required")
	}
	return nil
}

func shortID(value string) string {
	if len(value) <= 8 {
		return value
	}
	return value[:8]
}

func renderField(label, value string) string {
	return fmt.Sprintf("%-12s %s", label+":", value)
}

func formatExactTime(value time.Time) string {
	local := value.Local()
	return fmt.Sprintf("%s (%s)", local.Format("2006-01-02 15:04:05 MST"), value.UTC().Format("15:04:05 UTC"))
}

func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return "-"
	}

	return formatExactTime(*value)
}

func actionLabel(value action) string {
	switch value {
	case actionStartServer:
		return "Launch Tracking Server"
	case actionCreateDraft:
		return "Write Draft Only"
	case actionSendDraft:
		return "Send Existing Draft"
	case actionCreateSend:
		return "Compose And Send"
	case actionList:
		return "Browse Messages"
	case actionStats:
		return "Inspect Tracking Stats"
	case actionSimulate:
		return "Simulate Tracking Pixel"
	case actionNotes:
		return "Usage Notes"
	default:
		return "Mail Tracker"
	}
}

func confirmPreview(sendNow bool) (bool, error) {
	var confirmed bool
	title := "Save this draft?"
	if sendNow {
		title = "Send this message now?"
	}
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Affirmative("Yes").
				Negative("No").
				Value(&confirmed),
		),
	).WithTheme(formTheme).Run()
	return confirmed, err
}
