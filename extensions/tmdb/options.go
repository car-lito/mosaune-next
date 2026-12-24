package tmdb

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"mosaune/internal/extension"
)

// The settings other than the key: the country whose cinema releases are
// listed. They have their own file and revision, so that a form of the key
// and one of the country do not refuse each other.

const (
	optionsFile = "reglages.json"
	// defaultRegion is used when the time zone of the server gives no country
	// of the list: the texts are asked in French.
	defaultRegion = "FR"
	// automatic is the choice that follows the time zone.
	automatic = "auto"
)

type savedOptions struct {
	Format   int    `json:"format"`
	Revision int    `json:"revision"`
	Region   string `json:"region"`
	// Automatic: Region follows the time zone. It is saved all the same: the
	// versions before 0.15.3 read only it.
	Automatic bool `json:"automatic,omitempty"`
}

// zoneRegion is the country of the time zone of this server, if it is one of
// those offered.
func (r *running) zoneRegion() (region string, found bool) {
	if c := r.env.Zone.Country(); regionName(c) != "" {
		return c, true
	}
	return defaultRegion, false
}

// loadOptions reads the settings. Until a country is chosen, that of the time
// zone is used. An unreadable file is kept as it is: no form writes over it.
func (r *running) loadOptions() {
	region, _ := r.zoneRegion()
	r.options = savedOptions{Format: 1, Region: region, Automatic: true}
	raw, err := os.ReadFile(filepath.Join(r.env.Data, optionsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var s savedOptions
	if err != nil || json.Unmarshal(raw, &s) != nil || s.Format != 1 || regionName(s.Region) == "" {
		r.broken = true
		r.env.Log.Printf("%s illisible : %s utilisé", optionsFile, region)
		return
	}
	if s.Automatic {
		s.Region = region // the time zone may have changed
	}
	r.options = s
}

func (r *running) region() (string, int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.options.Region, r.options.Revision
}

var (
	errRegionChanged = errors.New("Le pays a changé depuis l’affichage de cette page. Rechargez-la et recommencez.")
	errOptionsBroken = errors.New("Les réglages enregistrés sont illisibles : ils sont gardés tels quels, rien n’est modifié.")
)

// writeRegion changes the country (automatic: that of the time zone) if the
// settings are still at revision. The lists of another country, saved, in
// memory or on their way, are dropped.
func (r *running) writeRegion(revision int, choice string) error {
	next := savedOptions{Format: 1, Revision: revision + 1, Region: choice}
	if choice == automatic {
		next.Automatic = true
		next.Region, _ = r.zoneRegion()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.broken:
		return errOptionsBroken
	case r.options.Revision != revision:
		return errRegionChanged
	case r.options.Region == next.Region && r.options.Automatic == next.Automatic:
		return nil
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := writeFile(r.env.Data, optionsFile, raw); err != nil {
		return err
	}
	same := r.options.Region == next.Region
	r.options = next
	if !same {
		r.dropLists()
		r.poke()
	}
	return nil
}

func (r *running) setRegion(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "revision", "region")
	revision, err := strconv.Atoi(values["revision"])
	if !ok || err != nil || (values["region"] != automatic && regionName(values["region"]) == "") {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	switch err := r.writeRegion(revision, values["region"]); {
	case errors.Is(err, errRegionChanged), errors.Is(err, errOptionsBroken):
		r.render(w, req, http.StatusConflict, "", err.Error())
	case err != nil:
		r.env.Log.Printf("réglages : %v", err)
		r.render(w, req, http.StatusInternalServerError, "", "Le pays n’a pas pu être enregistré dans le volume.")
	default:
		// Without a key nothing will come: the message must not say so.
		state := "region"
		if key, _ := r.current(); key == nil {
			state = "region-sans-cle"
		}
		w.Header().Set("Location", "./?etat="+state)
		w.WriteHeader(http.StatusSeeOther)
	}
}

// regions are the countries offered, by name: ISO 3166-1 codes.
var regions = []extension.Named{
	{ID: "ZA", Name: "Afrique du Sud"}, {ID: "DZ", Name: "Algérie"}, {ID: "DE", Name: "Allemagne"},
	{ID: "SA", Name: "Arabie saoudite"}, {ID: "AR", Name: "Argentine"}, {ID: "AU", Name: "Australie"},
	{ID: "AT", Name: "Autriche"}, {ID: "BE", Name: "Belgique"}, {ID: "BR", Name: "Brésil"},
	{ID: "BG", Name: "Bulgarie"}, {ID: "CM", Name: "Cameroun"}, {ID: "CA", Name: "Canada"},
	{ID: "CL", Name: "Chili"}, {ID: "CN", Name: "Chine"}, {ID: "CO", Name: "Colombie"},
	{ID: "KR", Name: "Corée du Sud"}, {ID: "CI", Name: "Côte d’Ivoire"}, {ID: "HR", Name: "Croatie"},
	{ID: "DK", Name: "Danemark"}, {ID: "EG", Name: "Égypte"}, {ID: "AE", Name: "Émirats arabes unis"},
	{ID: "ES", Name: "Espagne"}, {ID: "EE", Name: "Estonie"}, {ID: "US", Name: "États-Unis"},
	{ID: "FI", Name: "Finlande"}, {ID: "FR", Name: "France"}, {ID: "GR", Name: "Grèce"},
	{ID: "HK", Name: "Hong Kong"}, {ID: "HU", Name: "Hongrie"}, {ID: "IN", Name: "Inde"},
	{ID: "ID", Name: "Indonésie"}, {ID: "IE", Name: "Irlande"}, {ID: "IS", Name: "Islande"},
	{ID: "IL", Name: "Israël"}, {ID: "IT", Name: "Italie"}, {ID: "JP", Name: "Japon"},
	{ID: "LV", Name: "Lettonie"}, {ID: "LB", Name: "Liban"}, {ID: "LT", Name: "Lituanie"},
	{ID: "LU", Name: "Luxembourg"}, {ID: "MY", Name: "Malaisie"}, {ID: "MA", Name: "Maroc"},
	{ID: "MX", Name: "Mexique"}, {ID: "NO", Name: "Norvège"}, {ID: "NZ", Name: "Nouvelle-Zélande"},
	{ID: "NL", Name: "Pays-Bas"}, {ID: "PE", Name: "Pérou"}, {ID: "PH", Name: "Philippines"},
	{ID: "PL", Name: "Pologne"}, {ID: "PT", Name: "Portugal"}, {ID: "RO", Name: "Roumanie"},
	{ID: "GB", Name: "Royaume-Uni"}, {ID: "SN", Name: "Sénégal"}, {ID: "RS", Name: "Serbie"},
	{ID: "SG", Name: "Singapour"}, {ID: "SK", Name: "Slovaquie"}, {ID: "SI", Name: "Slovénie"},
	{ID: "SE", Name: "Suède"}, {ID: "CH", Name: "Suisse"}, {ID: "TW", Name: "Taïwan"},
	{ID: "CZ", Name: "Tchéquie"}, {ID: "TH", Name: "Thaïlande"}, {ID: "TN", Name: "Tunisie"},
	{ID: "TR", Name: "Turquie"}, {ID: "UA", Name: "Ukraine"}, {ID: "VN", Name: "Viêt Nam"},
}

func regionName(code string) string {
	for _, r := range regions {
		if r.ID == code {
			return r.Name
		}
	}
	return ""
}

type regionOption struct {
	Code, Name string
	Selected   bool
}

// regionOptions lists the choices, the automatic one first with the country it
// gives and why.
func (r *running) regionOptions() []regionOption {
	r.mu.RLock()
	current := r.options
	r.mu.RUnlock()
	auto, found := r.zoneRegion()
	why := "par défaut"
	if found {
		why = "d’après le fuseau horaire"
	}
	out := []regionOption{{automatic, "Automatique : " + regionName(auto) + ", " + why, current.Automatic}}
	for _, c := range regions {
		out = append(out, regionOption{c.ID, c.Name, !current.Automatic && c.ID == current.Region})
	}
	return out
}
