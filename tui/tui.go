package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/AykoSousa/gopherpass/vault"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type sessionState int

const (
	stateSetupPassword sessionState = iota
	stateMasterPassword
	stateMainList
	stateActionMenu
	stateForm
)

const minPasswordLength = 8

var (
	titleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00F0FF")).
			Bold(true).
			MarginLeft(2)

	accentStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7D56F4")).
			Bold(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF66")).
			Background(lipgloss.Color("#222222")).
			Padding(0, 1).
			Bold(true)

	normalStyle = lipgloss.NewStyle().
			Padding(0, 1)

	notifyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFF00")).
			Background(lipgloss.Color("#332200")).
			Padding(0, 1).
			Bold(true)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#626262")).
			Italic(true)
)

const banner = `
      ::::::::   ::::::::  :::::::::  :::    ::: :::::::::: :::::::::  :::::::::     :::      ::::::::   :::::::: 
    :+:    :+: :+:    :+: :+:    :+: :+:    :+: :+:        :+:    :+: :+:    :+:  :+: :+:   :+:    :+: :+:    :+: 
   +:+        +:+    +:+ +:+    +:+ +:+    +:+ +:+        +:+    +:+ +:+    +:+ +:+   +:+  +:+        +:+         
  :#:        +#+    +:+ +#++:++#+  +#++:++#++ +#++:++#   +#++:++#:  +#++:++#+ +#++:++#++: +#++:++#++ +#++:++#++   
 +#+   +#+# +#+    +#+ +#+        +#+    +#+ +#+        +#+    +#+ +#+       +#+     +#+        +#+        +#+    
#+#    #+# #+#    #+# #+#        #+#    #+# #+#        #+#    #+# #+#       #+#     #+# #+#    #+# #+#    #+#     
########   ########  ###        ###    ### ########## ###    ### ###       ###     ###  ########   ########       
`

type model struct {
	state          sessionState
	v              *vault.Vault
	masterPassword string

	passwordInput textinput.Model
	setupInputs   []textinput.Model
	setupIndex    int
	searchInput   textinput.Model
	isSearching   bool

	filteredCredentials []vault.Credential
	cursorList          int
	cursorMenu          int
	selectedEntry       *vault.Credential

	notification string
	clearTimer   *time.Timer

	menuOptions []string

	formInputs []textinput.Model
	formIndex  int
	isEditing  bool
}

type clearNotificationMsg struct{}

func newPasswordInput(placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	return ti
}

func initialModel() model {
	pi := newPasswordInput("Enter your master password...")
	pi.Focus()

	si := textinput.New()
	si.Placeholder = "Enter to filter..."
	si.Prompt = "🔍 "

	setupInputs := make([]textinput.Model, 2)
	setupInputs[0] = newPasswordInput("Create a master password...")
	setupInputs[1] = newPasswordInput("Confirm your master password...")
	setupInputs[0].Focus()

	initialState := stateMasterPassword
	if !vault.VaultExists() {
		initialState = stateSetupPassword
	}

	return model{
		state:         initialState,
		passwordInput: pi,
		setupInputs:   setupInputs,
		searchInput:   si,
		menuOptions:   []string{"Copy Username", "Copy Password", "Delete Record", "Back"},
	}
}

func (m model) Init() tea.Cmd {
	return textinput.Blink
}

func (m *model) initForm(credential *vault.Credential) {
	m.formInputs = make([]textinput.Model, 4)
	m.formIndex = 0

	for i := range m.formInputs {
		t := textinput.New()
		t.PromptStyle = lipgloss.NewStyle()

		switch i {
		case 0:
			t.Placeholder = "Title (ex: Personal Account)"
			if credential != nil {
				t.SetValue(credential.Title)
			}
		case 1:
			t.Placeholder = "Username / Email"
			if credential != nil {
				t.SetValue(credential.Username)
			}
		case 2:
			t.Placeholder = "Password"
			t.EchoMode = textinput.EchoPassword
			t.EchoCharacter = '•'
			if credential != nil {
				t.SetValue(credential.Password)
			}
		case 3:
			t.Placeholder = "Notes (optional)"
			if credential != nil {
				t.SetValue(credential.Notes)
			}
		}
		m.formInputs[i] = t
	}
	m.formInputs[0].Focus()
}

func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	_, err = stdin.Write([]byte(text))
	if err != nil {
		return err
	}
	stdin.Close()

	return cmd.Wait()
}

func (m *model) updateFilter() {
	if m.searchInput.Value() == "" {
		m.filteredCredentials = m.v.Credentials
		return
	}

	var filtered []vault.Credential
	query := strings.ToLower(m.searchInput.Value())
	for _, credential := range m.v.Credentials {
		if strings.Contains(strings.ToLower(credential.Title), query) || strings.Contains(strings.ToLower(credential.Username), query) {
			filtered = append(filtered, credential)
		}
	}
	m.filteredCredentials = filtered
	if m.cursorList >= len(m.filteredCredentials) {
		m.cursorList = max(0, len(m.filteredCredentials)-1)
	}
}

func (m *model) completeSetup() (tea.Model, tea.Cmd) {
	password := m.setupInputs[0].Value()
	confirm := m.setupInputs[1].Value()

	if len(password) < minPasswordLength {
		m.notification = fmt.Sprintf("⚠️ Password must be at least %d characters!", minPasswordLength)
		return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
	}

	if password != confirm {
		m.setupInputs[0].SetValue("")
		m.setupInputs[1].SetValue("")
		m.setupIndex = 0
		m.setupInputs[0].Focus()
		m.setupInputs[1].Blur()
		m.notification = "⚠️ Passwords do not match. Try again."
		return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
	}

	v := vault.NewVault()
	if err := v.Save(password); err != nil {
		m.notification = "⚠️ Failed to create vault. Try again."
		return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
	}

	m.v = v
	m.masterPassword = password
	m.filteredCredentials = v.Credentials
	m.state = stateMainList
	m.notification = "🔐 Master password configured successfully!"
	return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case clearNotificationMsg:
		m.notification = ""
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		}

		if m.state == stateSetupPassword {
			switch msg.String() {
			case "tab", "enter":
				if m.setupIndex < len(m.setupInputs)-1 {
					m.setupInputs[m.setupIndex].Blur()
					m.setupIndex++
					m.setupInputs[m.setupIndex].Focus()
					return m, nil
				}
				return m.completeSetup()

			case "shift+tab":
				if m.setupIndex > 0 {
					m.setupInputs[m.setupIndex].Blur()
					m.setupIndex--
					m.setupInputs[m.setupIndex].Focus()
				}
				return m, nil
			}

			m.setupInputs[m.setupIndex], cmd = m.setupInputs[m.setupIndex].Update(msg)
			return m, cmd
		}

		if m.state == stateMasterPassword {
			if msg.String() == "enter" {
				pass := m.passwordInput.Value()
				v, err := vault.LoadVault(pass)
				if err != nil {
					m.passwordInput.SetValue("")
					m.passwordInput.Placeholder = "Incorrect password! Try again..."
					return m, nil
				}
				m.v = v
				m.masterPassword = pass
				m.filteredCredentials = v.Credentials
				m.state = stateMainList
				return m, nil
			}
			m.passwordInput, cmd = m.passwordInput.Update(msg)
			return m, cmd
		}

		if m.state == stateMainList {
			if m.isSearching {
				if msg.Type == tea.KeyEscape || msg.String() == "enter" {
					m.isSearching = false
					m.searchInput.Blur()
					return m, nil
				}
				m.searchInput, cmd = m.searchInput.Update(msg)
				m.updateFilter()
				return m, cmd
			}

			switch msg.String() {
			case "/":
				m.isSearching = true
				m.searchInput.Focus()
				return m, nil

			case "up", "k":
				if m.cursorList > 0 {
					m.cursorList--
				}
			case "down", "j":
				if m.cursorList < len(m.filteredCredentials)-1 {
					m.cursorList++
				}

			case "u":
				if len(m.filteredCredentials) > 0 {
					credential := m.filteredCredentials[m.cursorList]
					_ = copyToClipboard(credential.Username)
					m.notification = fmt.Sprintf("📋 Username of '%s' copied!", credential.Username)
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				}
			case "p":
				if len(m.filteredCredentials) > 0 {
					credential := m.filteredCredentials[m.cursorList]
					_ = copyToClipboard(credential.Password)
					m.notification = fmt.Sprintf("📋 Password of '%s' copied!", credential.Password)
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				}

			case "n":
				m.isEditing = false
				m.initForm(nil)
				m.state = stateForm
				return m, nil

			case "e":
				if len(m.filteredCredentials) > 0 {
					m.isEditing = true
					m.selectedEntry = &m.filteredCredentials[m.cursorList]
					m.initForm(m.selectedEntry)
					m.state = stateForm
					return m, nil
				}

			case "enter":
				if len(m.filteredCredentials) > 0 {
					m.selectedEntry = &m.filteredCredentials[m.cursorList]
					m.cursorMenu = 0
					m.state = stateActionMenu
					return m, nil
				}
			}
			return m, nil
		}

		if m.state == stateActionMenu {
			switch msg.String() {
			case "up", "k":
				if m.cursorMenu > 0 {
					m.cursorMenu--
				}
			case "down", "j":
				if m.cursorMenu < len(m.menuOptions)-1 {
					m.cursorMenu++
				}
			case "esc":
				m.state = stateMainList
				return m, nil
			case "enter":
				switch m.cursorMenu {
				case 0:
					_ = copyToClipboard(m.selectedEntry.Username)
					m.notification = "📋 Username copied to the Clipboard!"
					m.state = stateMainList
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				case 1:
					_ = copyToClipboard(m.selectedEntry.Password)
					m.notification = "📋 Password copied to the Clipboard!"
					m.state = stateMainList
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				case 2:
					m.v.DeleteCredential(m.selectedEntry.ID)
					_ = m.v.Save(m.masterPassword)
					m.updateFilter()
					m.notification = "💥 Record deleted and vault saved!"
					m.state = stateMainList
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				case 3:
					m.state = stateMainList
				}
			}
		}

		if m.state == stateForm {
			switch msg.String() {
			case "esc":
				m.state = stateMainList
				return m, nil

			case "tab", "enter":
				if m.formIndex == len(m.formInputs)-1 {
					title := m.formInputs[0].Value()
					username := m.formInputs[1].Value()
					password := m.formInputs[2].Value()
					notes := m.formInputs[3].Value()

					if title == "" || username == "" || password == "" {
						m.notification = "⚠️ Title, Username and Password are required!"
						return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
					}

					if m.isEditing {
						m.v.EditCredential(m.selectedEntry.ID, title, username, password, notes)
						m.notification = "✨ Credential updated successfully!"
						_ = m.v.Save(m.masterPassword)
					} else {
						m.v.AddCredential(title, username, password, notes)
						m.notification = "✨ New credential added successfully!"
						_ = m.v.Save(m.masterPassword)
					}
					m.updateFilter()
					m.state = stateMainList
					return m, tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return clearNotificationMsg{} })
				}

				m.formInputs[m.formIndex].Blur()
				m.formIndex++
				m.formInputs[m.formIndex].Focus()
				return m, nil

			case "shift+tab":
				if m.formIndex > 0 {
					m.formInputs[m.formIndex].Blur()
					m.formIndex--
					m.formInputs[m.formIndex].Focus()
				}
				return m, nil
			}

			m.formInputs[m.formIndex], cmd = m.formInputs[m.formIndex].Update(msg)
			return m, cmd
		}
	}

	return m, nil
}

func (m model) View() string {
	var s strings.Builder

	s.WriteString(titleStyle.Render(banner))
	s.WriteString("\n")

	if m.notification != "" {
		s.WriteString("\n" + notifyStyle.Render(m.notification) + "\n\n")
	} else {
		s.WriteString("\n\n")
	}

	switch m.state {
	case stateSetupPassword:
		s.WriteString("🔐 FIRST SETUP: Configure your master password to protect the vault.\n\n")
		labels := []string{"Password:", "Confirm:"}
		for i, input := range m.setupInputs {
			if i == m.setupIndex {
				s.WriteString(selectedStyle.Render(labels[i]) + "\n" + input.View() + "\n\n")
			} else {
				s.WriteString(normalStyle.Render(labels[i]) + "\n" + input.View() + "\n\n")
			}
		}
		s.WriteString(helpStyle.Render(fmt.Sprintf("[Tab/Enter] Next • [Shift+Tab] Back • min %d chars • [Ctrl+C] Exit", minPasswordLength)))

	case stateMasterPassword:
		s.WriteString("🔒 RESTRICTED AREA: Enter the credentials of the local vault.\n\n")
		s.WriteString(m.passwordInput.View() + "\n\n")
		s.WriteString(helpStyle.Render("press [Enter] to decrypt • [Ctrl+C] to exit"))

	case stateMainList:
		s.WriteString(accentStyle.Render("🔑 YOUR VAULTS AVAILABLE\n\n"))
		s.WriteString(m.searchInput.View() + "\n\n")

		if len(m.filteredCredentials) == 0 {
			s.WriteString("No vault or credential found.\n\n")
		} else {
			for i, credential := range m.filteredCredentials {
				if i == m.cursorList {
					s.WriteString(selectedStyle.Render(fmt.Sprintf("👉 %d. %s - %s", i+1, credential.Title, credential.Username)) + "\n")
				} else {
					s.WriteString(normalStyle.Render(fmt.Sprintf("   %d. %s - %s", i+1, credential.Title, credential.Username)) + "\n")
				}
			}
		}

		s.WriteString("\n" + helpStyle.Render("▲/▼ Navigate • [Enter] Actions • [/] Search • [u] Copy Username • [p] Copy Password • [n] New • [e] Edit • [Ctrl+C] Exit"))

	case stateActionMenu:
		s.WriteString(accentStyle.Render(fmt.Sprintf("🛠️ MANAGE RECORD: %s - %s\n\n", m.selectedEntry.Title, m.selectedEntry.Username)))

		for i, option := range m.menuOptions {
			if i == m.cursorMenu {
				s.WriteString(selectedStyle.Render(fmt.Sprintf("👉 %s", option)) + "\n")
			} else {
				s.WriteString(normalStyle.Render(fmt.Sprintf("   %s", option)) + "\n")
			}
		}
		s.WriteString("\n" + helpStyle.Render("▲/▼ Select • [Enter] Confirm • [Esc] Back"))

	case stateForm:
		if m.isEditing {
			s.WriteString(accentStyle.Render("📝 EDIT CREDENTIAL\n\n"))
		} else {
			s.WriteString(accentStyle.Render("✨ ADD NEW CREDENTIAL\n\n"))
		}

		labels := []string{"Title:", "Username:", "Password:", "Notes:"}
		for i, input := range m.formInputs {
			if i == m.formIndex {
				s.WriteString(selectedStyle.Render(labels[i]) + "\n" + input.View() + "\n\n")
			} else {
				s.WriteString(normalStyle.Render(labels[i]) + "\n" + input.View() + "\n\n")
			}
		}
		s.WriteString(helpStyle.Render("[Tab/Enter] Next • [Shift+Tab] Back • [Esc] Cancel"))
	}

	return s.String()
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func Run() error {
	p := tea.NewProgram(initialModel())
	_, err := p.Run()
	return err
}
