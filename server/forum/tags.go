package forum

import "slices"

const NewsTag = "news"

func PublicTags() []string {
	return []string{
		"club", "hardware", "software", "slop", "meme",
		"art", "event", "historical", "help", "meta",
	}
}

// ParseTags puts selections in catalog order so a reordered retry is the same command.
func ParseTags(selected []string) ([]string, error) {
	catalog := PublicTags()
	if len(selected) > len(catalog) {
		return nil, ErrInvalidInput
	}
	tags := make([]string, 0, len(selected))
	for _, tag := range catalog {
		if slices.Contains(selected, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) != len(selected) {
		return nil, ErrInvalidInput
	}
	return tags, nil
}

func validTags(tags []string) bool {
	if len(tags) == 1 && tags[0] == NewsTag {
		return true
	}
	for _, tag := range PublicTags() {
		if len(tags) == 0 {
			return true
		}
		if tags[0] == tag {
			tags = tags[1:]
		}
	}
	return len(tags) == 0
}
