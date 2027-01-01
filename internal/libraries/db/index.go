// This file is part of libraries-repository-engine.
//
// Copyright 2021 ARDUINO SA (http://www.arduino.cc/)
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// You can be released from the requirements of the above licenses by purchasing
// a commercial license. Buying such a license is mandatory if you want to
// modify or otherwise use the software for commercial activities involving the
// Arduino software without disclosing the source code of your own applications.
// To purchase a commercial license, send an email to license@arduino.cc.

package db

import (
	"sort"
	"strings"

	semver "go.bug.st/relaxed-semver"
)

// Output structure used to generate library_index.json file
type indexOutput struct {
	Libraries []indexLibrary `json:"libraries"`
}

// Output structure used to generate library_index.json file
type indexLibrary struct {
	LibraryName      string             `json:"name"`
	Version          *semver.Version    `json:"version"`
	Author           string             `json:"author"`
	Maintainer       string             `json:"maintainer"`
	License          string             `json:"license,omitempty"`
	Sentence         string             `json:"sentence"`
	Paragraph        string             `json:"paragraph,omitempty"`
	Website          string             `json:"website,omitempty"`
	Category         string             `json:"category,omitempty"`
	Architectures    []string           `json:"architectures"`
	Types            []string           `json:"types,omitempty"`
	Repository       string             `json:"repository,omitempty"`
	ProvidesIncludes []string           `json:"providesIncludes,omitempty"`
	Dependencies     []*indexDependency `json:"dependencies,omitempty"`
	URL              string             `json:"url"`
	ArchiveFileName  string             `json:"archiveFileName"`
	Size             int64              `json:"size"`
	Checksum         string             `json:"checksum"`
	GitCommit        string             `json:"gitCommit,omitempty"`
}

type indexDependency struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// OutputLibraryIndex generates an object that once JSON-marshaled produces a json
// file suitable for the library installer (i.e. produce a valid library_index.json file).
// maxVersionsPerLibrary limits the number of releases included per library, picking
// releases round-robin across major versions (the latest release of each major version
// first, then the second latest of each, and so on) until the limit is reached.
// A value <= 0 means no limit.
func (db *DB) OutputLibraryIndex(maxVersionsPerLibrary int) (any, error) {
	libraries := make([]indexLibrary, 0, len(db.Libraries))

	for _, lib := range db.Libraries {
		libraryReleases := db.FindReleasesOfLibrary(lib)

		if maxVersionsPerLibrary > 0 && len(libraryReleases) > maxVersionsPerLibrary {
			libraryReleases = selectReleasesWithMajorVersionCoverage(libraryReleases, maxVersionsPerLibrary)
		}

		for _, libraryRelease := range libraryReleases {
			// Skip malformed release
			if libraryRelease.Size == 0 || libraryRelease.Checksum == "" {
				continue
			}

			deps := []*indexDependency{}
			for _, dep := range libraryRelease.Dependencies {
				deps = append(deps, &indexDependency{
					Name:    dep.Name,
					Version: dep.Version,
				})
			}

			// Copy db.Library into db.indexLibrary
			libraries = append(libraries, indexLibrary{
				LibraryName:      libraryRelease.LibraryName,
				Version:          libraryRelease.Version,
				Author:           libraryRelease.Author,
				Maintainer:       libraryRelease.Maintainer,
				License:          libraryRelease.License,
				Sentence:         libraryRelease.Sentence,
				Paragraph:        libraryRelease.Paragraph,
				Website:          libraryRelease.Website,
				Category:         lib.LatestCategory,
				Architectures:    libraryRelease.Architectures,
				Types:            libraryRelease.Types,
				ArchiveFileName:  libraryRelease.ArchiveFileName,
				URL:              libraryRelease.URL,
				Size:             libraryRelease.Size,
				Checksum:         libraryRelease.Checksum,
				GitCommit:        libraryRelease.GitCommit,
				Repository:       lib.Repository,
				ProvidesIncludes: libraryRelease.Includes,
				Dependencies:     deps,
			})
		}

	}

	index := indexOutput{
		Libraries: libraries,
	}
	return &index, nil
}

// sortReleasesByVersionDescending returns a new slice with the given releases sorted
// from the highest to the lowest version.
func sortReleasesByVersionDescending(releases []*Release) []*Release {
	sorted := make([]*Release, len(releases))
	copy(sorted, releases)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[j].Version.LessThan(sorted[i].Version)
	})
	return sorted
}

// selectReleasesWithMajorVersionCoverage returns up to maxCount releases, picking them
// round-robin across major versions: the latest release of each major version is picked
// first, then the second latest of each major version that still has one, and so on,
// until maxCount is reached or there are no more releases to pick.
func selectReleasesWithMajorVersionCoverage(releases []*Release, maxCount int) []*Release {
	sorted := sortReleasesByVersionDescending(releases)

	// Group releases by major version, preserving the descending order of both the
	// major versions (buckets) and the releases within each bucket.
	var buckets [][]*Release
	bucketIndexByMajor := map[string]int{}
	for _, release := range sorted {
		major := majorVersion(release.Version)
		if i, ok := bucketIndexByMajor[major]; ok {
			buckets[i] = append(buckets[i], release)
		} else {
			bucketIndexByMajor[major] = len(buckets)
			buckets = append(buckets, []*Release{release})
		}
	}

	selected := make([]*Release, 0, maxCount)
	for round := 0; len(selected) < maxCount; round++ {
		pickedAny := false
		for _, bucket := range buckets {
			if len(selected) >= maxCount {
				break
			}
			if round < len(bucket) {
				selected = append(selected, bucket[round])
				pickedAny = true
			}
		}
		if !pickedAny {
			break
		}
	}

	return sortReleasesByVersionDescending(selected)
}

// majorVersion returns the major version component of the given version, used to
// group releases belonging to the same major version.
func majorVersion(version *semver.Version) string {
	return strings.SplitN(string(version.NormalizedString()), ".", 2)[0]
}
