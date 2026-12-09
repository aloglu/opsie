package mcp

import (
	"encoding/base64"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const iconDarkSVG = `<svg viewBox="0 0 256 256" fill="none" xmlns="http://www.w3.org/2000/svg">` +
	`<rect width="256" height="256" rx="44" fill="#000000"/>` +
	`<g shape-rendering="crispEdges">` +
	`<rect x="72" y="30" width="112" height="10" fill="#ffffff"/>` +
	`<rect x="66" y="35" width="6" height="5" fill="#ffffff"/>` +
	`<rect x="184" y="35" width="6" height="5" fill="#ffffff"/>` +
	`<rect x="66" y="43" width="6" height="10" fill="#ffffff"/>` +
	`<rect x="184" y="43" width="6" height="10" fill="#ffffff"/>` +
	`<rect x="66" y="56" width="6" height="5" fill="#d4d4d4"/>` +
	`<rect x="72" y="56" width="80" height="10" fill="#d4d4d4"/>` +
	`<rect x="172" y="56" width="12" height="10" fill="#d4d4d4"/>` +
	`<rect x="184" y="56" width="6" height="5" fill="#d4d4d4"/>` +
	`<rect x="72" y="69" width="80" height="10" fill="#6b6b6b"/>` +
	`<rect x="66" y="74" width="6" height="5" fill="#6b6b6b"/>` +
	`<rect x="172" y="69" width="12" height="10" fill="#6b6b6b"/>` +
	`<rect x="184" y="74" width="6" height="5" fill="#6b6b6b"/>` +
	`<rect x="66" y="82" width="6" height="10" fill="#5e5e5e"/>` +
	`<rect x="184" y="82" width="6" height="10" fill="#5e5e5e"/>` +
	`<rect x="72" y="106" width="100" height="10" fill="#555555"/>` +
	`<rect x="66" y="111" width="6" height="5" fill="#555555"/>` +
	`<rect x="184" y="111" width="6" height="5" fill="#555555"/>` +
	`<rect x="66" y="119" width="6" height="10" fill="#555555"/>` +
	`<rect x="184" y="119" width="6" height="10" fill="#555555"/>` +
	`<rect x="66" y="132" width="6" height="5" fill="#4f4f4f"/>` +
	`<rect x="72" y="132" width="112" height="10" fill="#4f4f4f"/>` +
	`<rect x="184" y="132" width="6" height="5" fill="#4f4f4f"/>` +
	`</g>` +
	`<g font-family="ui-monospace,SFMono-Regular,Menlo,monospace" font-size="13" font-weight="600">` +
	`<text x="79" y="52" fill="#a3a3a3">[ ]</text><circle cx="87.5" cy="48" r="3.4" fill="#ffffff"/>` +
	`<text x="104" y="52" fill="#a3a3a3">[ ]</text><circle cx="112.5" cy="48" r="3.2" stroke="#b5b5b5" stroke-width="1.2"/>` +
	`<text x="128" y="52" fill="#ffffff">&gt;_</text>` +
	`<text x="79" y="91" fill="#a3a3a3">[ ]</text><circle cx="87.5" cy="87" r="3.4" fill="#ffffff"/>` +
	`<text x="104" y="91" fill="#a3a3a3">[ ]</text><circle cx="112.5" cy="87" r="3.2" stroke="#b5b5b5" stroke-width="1.2"/>` +
	`<text x="79" y="128" fill="#a3a3a3">[ ]</text><circle cx="87.5" cy="124" r="3.4" fill="#ffffff"/>` +
	`<text x="104" y="128" fill="#a3a3a3">[ ]</text><circle cx="112.5" cy="124" r="3.2" stroke="#b5b5b5" stroke-width="1.2"/>` +
	`<text x="128" y="128" fill="#ffffff">&gt;_</text>` +
	`</g>` +
	`<path d="M16 103H28L34 93L46 115L57 94H128L133 90L140 103H147L163 60L174 123L184 103H196L208 81L221 103H240" stroke="#ffffff" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>` +
	`<g shape-rendering="crispEdges">` +
	`<rect x="22" y="168" width="32" height="8" fill="#ffffff"/><rect x="16" y="176" width="44" height="4" fill="#ffffff"/>` +
	`<rect x="16" y="180" width="12" height="10" fill="#ffffff"/><rect x="48" y="180" width="12" height="10" fill="#ffffff"/>` +
	`<rect x="16" y="190" width="12" height="14" fill="#636363"/><rect x="48" y="190" width="12" height="14" fill="#636363"/>` +
	`<rect x="22" y="204" width="32" height="10" fill="#636363"/>` +
	`<rect x="66" y="168" width="38" height="8" fill="#ffffff"/><rect x="66" y="176" width="44" height="4" fill="#ffffff"/>` +
	`<rect x="66" y="180" width="12" height="10" fill="#ffffff"/><rect x="98" y="180" width="12" height="10" fill="#ffffff"/>` +
	`<rect x="66" y="190" width="12" height="14" fill="#636363"/><rect x="98" y="190" width="12" height="14" fill="#636363"/>` +
	`<rect x="66" y="204" width="38" height="10" fill="#636363"/><rect x="66" y="214" width="12" height="14" fill="#636363"/>` +
	`<rect x="122" y="168" width="38" height="8" fill="#ffffff"/><rect x="116" y="176" width="12" height="10" fill="#ffffff"/>` +
	`<rect x="116" y="186" width="38" height="4" fill="#ffffff"/><rect x="122" y="190" width="38" height="6" fill="#636363"/>` +
	`<rect x="148" y="196" width="12" height="8" fill="#636363"/><rect x="116" y="204" width="38" height="10" fill="#636363"/>` +
	`<rect x="166" y="155" width="18" height="9" fill="#ffffff"/><rect x="166" y="170" width="18" height="20" fill="#ffffff"/>` +
	`<rect x="166" y="190" width="18" height="24" fill="#636363"/>` +
	`<rect x="196" y="168" width="32" height="8" fill="#ffffff"/><rect x="190" y="176" width="44" height="4" fill="#ffffff"/>` +
	`<rect x="190" y="180" width="12" height="10" fill="#ffffff"/><rect x="222" y="180" width="12" height="10" fill="#ffffff"/>` +
	`<rect x="190" y="188" width="44" height="6" fill="#ffffff"/><rect x="190" y="194" width="12" height="10" fill="#636363"/>` +
	`<rect x="196" y="204" width="38" height="10" fill="#636363"/>` +
	`</g></svg>`

const iconLightSVG = `<svg viewBox="0 0 256 256" fill="none" xmlns="http://www.w3.org/2000/svg">` +
	`<defs>` +
	`<linearGradient id="g" x1="16" y1="103" x2="240" y2="103" gradientUnits="userSpaceOnUse">` +
	`<stop stop-color="#9b5de5"/><stop offset="0.35" stop-color="#f15bb5"/><stop offset="0.65" stop-color="#a855f7"/><stop offset="1" stop-color="#ff3b8d"/>` +
	`</linearGradient>` +
	`<filter id="n" x="-15%" y="-15%" width="130%" height="130%"><feGaussianBlur stdDeviation="2.5" result="b"/><feMerge><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge></filter>` +
	`</defs>` +
	`<rect width="256" height="256" rx="44" fill="#000000"/>` +
	`<g shape-rendering="crispEdges">` +
	`<rect x="72" y="30" width="112" height="10" fill="#7c3aed"/>` +
	`<rect x="66" y="35" width="6" height="5" fill="#7c3aed"/>` +
	`<rect x="184" y="35" width="6" height="5" fill="#7c3aed"/>` +
	`<rect x="66" y="43" width="6" height="10" fill="#8b3fe8"/>` +
	`<rect x="184" y="43" width="6" height="10" fill="#8b3fe8"/>` +
	`<rect x="66" y="56" width="6" height="5" fill="#c026a3"/>` +
	`<rect x="72" y="56" width="80" height="10" fill="#c026a3"/>` +
	`<rect x="172" y="56" width="12" height="10" fill="#c026a3"/>` +
	`<rect x="184" y="56" width="6" height="5" fill="#c026a3"/>` +
	`<rect x="72" y="69" width="80" height="10" fill="#ec167f"/>` +
	`<rect x="66" y="74" width="6" height="5" fill="#ec167f"/>` +
	`<rect x="172" y="69" width="12" height="10" fill="#ec167f"/>` +
	`<rect x="184" y="74" width="6" height="5" fill="#ec167f"/>` +
	`<rect x="66" y="82" width="6" height="10" fill="#ff3b7f"/>` +
	`<rect x="184" y="82" width="6" height="10" fill="#ff3b7f"/>` +
	`<rect x="72" y="106" width="100" height="10" fill="#f01879"/>` +
	`<rect x="66" y="111" width="6" height="5" fill="#f01879"/>` +
	`<rect x="184" y="111" width="6" height="5" fill="#f01879"/>` +
	`<rect x="66" y="119" width="6" height="10" fill="#8b46e5"/>` +
	`<rect x="184" y="119" width="6" height="10" fill="#8b46e5"/>` +
	`<rect x="66" y="132" width="6" height="5" fill="#ff5a8a"/>` +
	`<rect x="72" y="132" width="112" height="10" fill="#ff5a8a"/>` +
	`<rect x="184" y="132" width="6" height="5" fill="#ff5a8a"/>` +
	`</g>` +
	`<g font-family="ui-monospace,SFMono-Regular,Menlo,monospace" font-size="13" font-weight="600">` +
	`<text x="79" y="52" fill="#8b5cf6">[ ]</text><circle cx="87.5" cy="48" r="3.4" fill="#ff1e7a"/>` +
	`<text x="104" y="52" fill="#8b5cf6">[ ]</text><circle cx="112.5" cy="48" r="3.2" stroke="#a78bfa" stroke-width="1.2"/>` +
	`<text x="128" y="52" fill="#ff2e88">&gt;_</text>` +
	`<text x="79" y="91" fill="#8b5cf6">[ ]</text><circle cx="87.5" cy="87" r="3.4" fill="#ff1e7a"/>` +
	`<text x="104" y="91" fill="#8b5cf6">[ ]</text><circle cx="112.5" cy="87" r="3.2" stroke="#a78bfa" stroke-width="1.2"/>` +
	`<text x="79" y="128" fill="#8b5cf6">[ ]</text><circle cx="87.5" cy="124" r="3.4" fill="#ff1e7a"/>` +
	`<text x="104" y="128" fill="#8b5cf6">[ ]</text><circle cx="112.5" cy="124" r="3.2" stroke="#a78bfa" stroke-width="1.2"/>` +
	`<text x="128" y="128" fill="#ff2e88">&gt;_</text>` +
	`</g>` +
	`<path d="M16 103H28L34 93L46 115L57 94H128L133 90L140 103H147L163 60L174 123L184 103H196L208 81L221 103H240" stroke="url(#g)" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round" filter="url(#n)"/>` +
	`<g shape-rendering="crispEdges">` +
	`<rect x="22" y="168" width="32" height="8" fill="#8b44d6"/><rect x="16" y="176" width="44" height="4" fill="#8b44d6"/>` +
	`<rect x="16" y="180" width="12" height="10" fill="#8b44d6"/><rect x="48" y="180" width="12" height="10" fill="#8b44d6"/>` +
	`<rect x="16" y="190" width="12" height="14" fill="#f51878"/><rect x="48" y="190" width="12" height="14" fill="#f51878"/>` +
	`<rect x="22" y="204" width="32" height="10" fill="#f51878"/>` +
	`<rect x="66" y="168" width="38" height="8" fill="#8b44d6"/><rect x="66" y="176" width="44" height="4" fill="#8b44d6"/>` +
	`<rect x="66" y="180" width="12" height="10" fill="#8b44d6"/><rect x="98" y="180" width="12" height="10" fill="#8b44d6"/>` +
	`<rect x="66" y="190" width="12" height="14" fill="#f51878"/><rect x="98" y="190" width="12" height="14" fill="#f51878"/>` +
	`<rect x="66" y="204" width="38" height="10" fill="#f51878"/><rect x="66" y="214" width="12" height="14" fill="#f51878"/>` +
	`<rect x="122" y="168" width="38" height="8" fill="#8b44d6"/><rect x="116" y="176" width="12" height="10" fill="#8b44d6"/>` +
	`<rect x="116" y="186" width="38" height="4" fill="#8b44d6"/><rect x="122" y="190" width="38" height="6" fill="#f51878"/>` +
	`<rect x="148" y="196" width="12" height="8" fill="#f51878"/><rect x="116" y="204" width="38" height="10" fill="#f51878"/>` +
	`<rect x="166" y="155" width="18" height="9" fill="#8b44d6"/><rect x="166" y="170" width="18" height="20" fill="#8b44d6"/>` +
	`<rect x="166" y="190" width="18" height="24" fill="#f51878"/>` +
	`<rect x="196" y="168" width="32" height="8" fill="#8b44d6"/><rect x="190" y="176" width="44" height="4" fill="#8b44d6"/>` +
	`<rect x="190" y="180" width="12" height="10" fill="#8b44d6"/><rect x="222" y="180" width="12" height="10" fill="#8b44d6"/>` +
	`<rect x="190" y="188" width="44" height="6" fill="#f51878"/><rect x="190" y="194" width="12" height="10" fill="#f51878"/>` +
	`<rect x="196" y="204" width="38" height="10" fill="#f51878"/>` +
	`</g></svg>`

func svgDataURI(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

func serverIcons() []sdk.Icon {
	return []sdk.Icon{
		{
			Source:   svgDataURI(iconDarkSVG),
			MIMEType: "image/svg+xml",
			Sizes:    []string{"any"},
			Theme:    sdk.IconThemeDark,
		},
		{
			Source:   svgDataURI(iconLightSVG),
			MIMEType: "image/svg+xml",
			Sizes:    []string{"any"},
			Theme:    sdk.IconThemeLight,
		},
	}
}
