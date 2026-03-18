package phone

import "strings"

// NormalizeForWhatsApp converts a Nigerian phone number to WhatsApp JID format.
// Input: "08138776065", "+2348138776065", "2348138776065"
// Output: "2348138776065@s.whatsapp.net"
func NormalizeForWhatsApp(input string) string {
	n := strings.TrimSpace(input)
	n = strings.ReplaceAll(n, " ", "")
	n = strings.ReplaceAll(n, "-", "")
	n = strings.ReplaceAll(n, "+", "")

	// Convert local format to international
	if strings.HasPrefix(n, "0") && len(n) >= 10 {
		n = "234" + n[1:]
	}

	// Strip @s.whatsapp.net if already present
	n = strings.TrimSuffix(n, "@s.whatsapp.net")

	return n + "@s.whatsapp.net"
}

// ExtractNumber returns just the numeric part without the WhatsApp suffix.
func ExtractNumber(jid string) string {
	return strings.TrimSuffix(jid, "@s.whatsapp.net")
}
