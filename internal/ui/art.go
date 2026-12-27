package ui

import "github.com/egoist/mygo/ui"

func stroke(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var (
	calendarIcon = stroke("M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM7 3v4m10-4v4M3 10h18M7 14h2m3 0h2m3 0h.5M7 17h2m3 0h2")
	searchIcon   = stroke("M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 1 1 13 0ZM15.2 15.2 21 21")
	plus         = stroke("M5 12h14M12 5v14")
	down         = stroke("M12 3v12m-5-5 5 5 5-5M3 14v4q0 3 3 3h12q3 0 3-3v-4")
	feed         = stroke("M4 4a16 16 0 0 1 16 16M4 10a10 10 0 0 1 10 10M7 18.5a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0Z")
	speed        = stroke("M3.8 18A9.5 9.5 0 1 1 20.2 18H3.8ZM12 14l5-6M6 12h.5M8 8l.5.5M12 6v.5M18 12h-.5")
	check        = stroke("M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0ZM7.5 12l3 3 6-6")
	serverIcon   = stroke("M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2ZM3 12h18M7 7.5h1m-1 9h1")
	refreshIcon  = stroke("M20.5 10a8.5 8.5 0 0 0-15-3l-2 3m0-6v6H9m-5.5 4a8.5 8.5 0 0 0 15 3l2-3m0 6v-6H15")
	closeIcon    = stroke("M6 6l12 12M18 6 6 18")
	backIcon     = stroke("M10 5l-7 7 7 7M3 12h18")
	tune         = stroke("M3 7h4m5 0h9M3 17h10m5 0h3M12 7a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Zm6 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Z")
	logo         = ui.MustParseSVG([]byte(`<svg viewBox="0 0 40 40">
 <path fill="white" d="M6 12Q6 4 11 8L17 12H23L29 8Q34 4 34 12V26Q34 33 27 33H13Q6 33 6 26Z"/>
 <path fill="#5965EC" d="M17 17Q17 15 19 16L27 21Q28 22 27 23L19 28Q17 29 17 27Z"/>
 </svg>`))
)

// An original little rooftop television for the empty workbench.
var television = ui.MustParseSVG([]byte(`<svg viewBox="0 0 240 144">
 <ellipse cx="120" cy="131" rx="93" ry="6" fill="#E6EBFF"/>
 <circle cx="120" cy="79" r="63" fill="#F2F4FF"/>
 <path fill="#DEE5FF" d="M10 94h50V82H42a11 11 0 0 0-21 2Q10 84 10 94ZM170 65h58q0-9-9-9a14 14 0 0 0-27-1q-22-2-22 10Z"/>
 <path fill="#FFC166" d="M46 21Q47 33 58 34Q47 35 46 47Q45 35 34 34Q45 33 46 21ZM199 99Q200 108 209 109Q200 110 199 119Q198 110 189 109Q198 108 199 99Z"/>
 <path d="M178 15v14m-7-7h14M34 108v9m-4-4h8" fill="none" stroke="#98A8FC" stroke-width="3" stroke-linecap="round"/>
 <path d="M103 13l17 24 18-24" fill="none" stroke="#717DDC" stroke-width="4" stroke-linecap="round"/>
 <circle cx="103" cy="13" r="4" fill="#FF997E"/><circle cx="138" cy="13" r="4" fill="#FF997E"/>
 <path d="M80 119v8h12v-8m56 0v8h12v-8" stroke="#4652B6" stroke-width="6" stroke-linejoin="round"/>
 <rect x="52" y="35" width="136" height="88" rx="17" fill="#4A58C1"/>
 <rect x="52" y="32" width="136" height="86" rx="17" fill="#7385FA"/>
 <rect x="61" y="42" width="97" height="66" rx="11" fill="#4554BF"/>
 <rect x="65" y="46" width="89" height="58" rx="8" fill="#B7D9FF"/>
 <circle cx="133" cy="66" r="11" fill="#FFE594"/>
 <path fill="#FFF" d="M73 65h26q0-5-6-5a7 7 0 0 0-13 0q-7 0-7 5Z"/>
 <path fill="#949FF6" d="M65 86L88 70 116 88 154 72V95H65Z"/>
 <path fill="#6472DD" d="M65 87l24 6 32-14 33 10v7q0 8-8 8H73q-8 0-8-8Z"/>
 <path fill="#FFF" d="M103 66q0-3 3-2l15 10q2 1 0 3l-15 10q-3 1-3-2Z"/>
 <circle cx="172" cy="56" r="7" fill="#FFDA91"/><circle cx="172" cy="76" r="7" fill="#DFE8FF"/>
 <path d="M167 94h10m-10 6h10" stroke="#4451BB" stroke-width="3" stroke-linecap="round"/>
 </svg>`))
