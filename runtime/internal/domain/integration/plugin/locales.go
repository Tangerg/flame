package plugin

import (
	"fmt"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"golang.org/x/text/language"
)

const MaxLocaleTagBytes = 128

var baseLocale = language.English

type Locale struct {
	Tag   string `json:"tag"`
	Title string `json:"title"`
	Entry string `json:"entry"`
}

func (l Locale) name() string { return l.Tag }

func (l *Locale) admit() error {
	if err := validateTranslationTag(l.Tag); err != nil {
		return err
	}
	if err := validateTitle(l.Title); err != nil {
		return err
	}
	return validateEntry(l.Entry, ".json")
}

func (i Installation) AuthorizeLocale(release Release, digest framevalue.Digest, tag string) (Locale, error) {
	if err := i.authorizePresentation(release, digest); err != nil {
		return Locale{}, err
	}
	for _, value := range release.declaration.Locales {
		if value.Tag == tag {
			return value, nil
		}
	}
	return Locale{}, fmt.Errorf("%w: locale %q", ErrLocaleMissing, tag)
}

var undeterminedBase, _, _ = language.Und.Raw()

func validateTranslationTag(value string) error {
	tag, err := language.Parse(value)
	base, _, _ := tag.Raw()
	if err != nil || tag.String() != value || base == undeterminedBase || len(value) > MaxLocaleTagBytes {
		return fmt.Errorf("%q is no canonical language tag", value)
	}
	if tag == baseLocale {
		return fmt.Errorf("the texts in %s stand without a language tag", baseLocale)
	}
	return nil
}
