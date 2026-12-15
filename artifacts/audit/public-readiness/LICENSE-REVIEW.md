# License review · owner decision required

No root license was present. OCI build defaults and packaging/debian/copyright say UNLICENSED. No CLA or copyright assignment was identified. Git attribution is not proof of ownership. Confirm contributor and employer rights, provenance of the four original design references, comparison material, UI icons, logo and historical screenshots. Confirm any borrowed code and retain its notices.

The proposed text is [GNU AGPL v3](https://www.gnu.org/licenses/agpl-3.0.txt). Do not apply it until rights are cleared and the owner selects AGPL-3.0-only or AGPL-3.0-or-later. Then copy the unmodified text into LICENSE, add the chosen SPDX notice to source and distribution metadata, update README, package copyright, build defaults and source delivery. AGPL permits commercial use. Operators of a modified network service must offer corresponding source to remote users under section 13. A managed-service restriction would require different terms such as a source-available license and separate legal review.

## Dependency inventory

Inspected the license files for 19 Go requirements from go.mod in the module cache. chi, pgx family, interpolate, goose and multierr use permissive notices. uuid, kr, sftp, go-internal and x packages include BSD-style terms. jsonschema includes Apache-2.0. yaml.v3 includes both MIT and Apache material. Retain the applicable copyrights, license texts and any NOTICE files. Review transitive packages and toolchain notices against the actual shipped binary.

The web lockfile contains 360 entries excluding the root. MIT 287, Apache-2.0 23, ISC 15, MPL-2.0 12, BSD-2-Clause 10, BlueOak-1.0.0 6, BSD-3-Clause 3, 0BSD 2, Python-2.0 1 and MIT OR CC0-1.0 1. This includes development and platform-specific packages. Check MPL file-level obligations and secondary-license eligibility, attribution for bundled icons, fonts, Material assets and base-image packages. SPDX inventory is not a notices bundle. Review the final redistributed files and assemble required notices before publishing.

No blanket compatibility determination or license grant is made. Legal provenance, applicable notices and the brand policy remain release blockers.
