package output

// d~start(+ousr, :output_impl.user_settings)

import (
	"encoding/xml"
	"os"

	"drift/internal/fileio"
)

// UserSettings stores per-user preferences read from .drift/user-settings.xml.
// This file is NOT committed to git (excluded by .drift/.gitignore created by
// drift init). Each developer on a project can have different settings.
type UserSettings struct {
	Theme string
}

type settingsXML struct {
	XMLName xml.Name `xml:"settings"`
	Theme   string   `xml:"theme"`
}

// ParseUserSettings parses the bytes of a user-settings.xml file. Malformed
// XML returns an error.
func ParseUserSettings(data []byte) (UserSettings, error) {
	var raw settingsXML
	if err := xml.Unmarshal(data, &raw); err != nil {
		return UserSettings{}, err
	}
	return UserSettings{Theme: raw.Theme}, nil
}

// LoadUserSettings reads .drift/user-settings.xml via the Session. Returns
// (UserSettings{}, nil) if the file does not exist — the normal case for
// fresh projects or users who haven't set a preference.
func LoadUserSettings(sess *fileio.Session) (UserSettings, error) {
	data, err := sess.Read("user-settings.xml")
	if err != nil {
		if os.IsNotExist(err) {
			return UserSettings{}, nil
		}
		return UserSettings{}, err
	}
	return ParseUserSettings(data)
}

// SaveUserSettings writes settings to .drift/user-settings.xml via the Session.
// The Session creates .drift/ if it does not exist and writes atomically.
func SaveUserSettings(sess *fileio.Session, settings UserSettings) error {
	raw := settingsXML{Theme: settings.Theme}
	data, err := xml.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return sess.Write("user-settings.xml", data)
}

// d~end(+ousr)
