package piwigo

// Tags builds the tag list for an image.
func Tags(image *ImageInfo) []string {
	tags := make([]string, 0, len(image.Tags))
	for _, tag := range image.Tags {
		tags = append(tags, tag.Name)
	}
	return tags
}

// Albums builds the album list for an image.
func Albums(image *ImageInfo, categories []Category, prefix, importAlbum string) []string {
	return albumsFromMap(image, buildCategoryMap(categories), prefix, importAlbum)
}

func buildCategoryMap(categories []Category) map[string]string {
	catMap := make(map[string]string, len(categories))
	for _, cat := range categories {
		catMap[cat.ID] = cat.Name
	}
	return catMap
}

func albumsFromMap(image *ImageInfo, catMap map[string]string, prefix, importAlbum string) []string {
	albums := make([]string, 0, len(image.Categories)+1)

	if importAlbum != "" {
		albums = append(albums, importAlbum)
	}

	for _, cat := range image.Categories {
		name := catMap[cat.ID]
		if name == "" {
			continue
		}
		if prefix != "" {
			albums = append(albums, prefix+name)
		} else {
			albums = append(albums, name)
		}
	}

	return albums
}
