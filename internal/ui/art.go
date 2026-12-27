package ui

import "github.com/egoist/mygo/ui"

func stroke(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var (
	homeIcon     = stroke("M3 10.5 12 3l9 7.5v9A1.5 1.5 0 0 1 19.5 21h-5v-7h-5v7h-5A1.5 1.5 0 0 1 3 19.5Z")
	libraryIcon  = stroke("M3 5a2 2 0 0 1 2-2h5v18H5a2 2 0 0 1-2-2ZM3 7h7m-7 10h7M13 5l5-1 3 16-5 1ZM14 9l5-1m-4 9 5-1")
	forwardIcon  = stroke("m9 5 7 7-7 7")
	prevIcon     = stroke("m15 5-7 7 7 7")
	sunIcon      = stroke("M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5")
	moonIcon     = stroke("M21 14a9 9 0 0 1-11-11 9.3 9.3 0 1 0 11 11Z")
	gridIcon     = stroke("M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z")
	listIcon     = stroke("M4 5h.5M4 12h.5M4 19h.5M9 5h12M9 12h12M9 19h12")
	alertIcon    = stroke("M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM12 7.5v5M12 16v.3")
	filmIcon     = stroke("M3 5h18v14H3zM7 5v14M17 5v14M3 10h4m10 0h4M3 14h4m10 0h4")
	clockIcon    = stroke("M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM12 7v5l4 2")
	editIcon     = stroke("m4 16 12-12a3 3 0 0 1 4 4L8 20l-5 1Zm10-10 4 4M13 21h8")
	trashIcon    = stroke("M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7")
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

// Seaside local train, drawn for the first-run banner.
var coast = ui.MustParseSVG([]byte(`<svg viewBox="0 0 520 200">
<circle cx="376" cy="90" r="61" fill="#FFDACD"/><circle cx="376" cy="90" r="48" fill="#FFBAA2"/>
<path fill="#FFFFFF" d="M87 101q4-10 19-9 5-21 24-15 10-20 27-18 20 0 23 16 19-7 27 11 24-4 29 15zM273 62q3-12 19-9 6-9 13-7 14-21 35-2 16-1 18 9 19-3 24 9zM398 92q7-9 19-10 8-18 25-12 19-34 52-14 13-7 26-1v37z"/>
<path fill="#ADAFE7" d="M41 169Q155 138 232 76L247 77Q290 117 367 139L480 174V200H41Z"/>
<path fill="#F6F5FF" d="M174 116Q209 96 232 76L247 77Q266 94 294 109L267 102 270 110 247 99 244 111 232 94 210 112 211 103Z"/>
<path fill="#9A9BDD" d="M0 181 94 140 128 137 164 148 201 137 270 151 330 145 370 155 415 135 477 125 520 103V200H0Z"/>
<path fill="#777DC5" d="M70 172h57v-18h10v-7h19v14h21v-8h10v-6h18v23h91v-21h21v-9h12v-10h22v29h20v-19h17v11h22v-23h21v30h89v42H70Z"/>
<g stroke="#696BA8" fill="none" stroke-width="1.6"><path d="M220 44q9-2 14 6 5-8 14-8M185 61q6-4 11 4 4-7 9-6M258 28q6-2 10 4 4-7 10-6M110 85Q310 143 457 41L520 10M308 95Q375 99 457 55L520 28"/></g>
<path stroke="#575990" stroke-width="6" d="M454 18 471 194M435 47 479 41M443 62 479 56M128 95 136 194M115 107 144 103"/>
<path d="M43 197 520 162V200H43Z" fill="#494C88"/>
<path fill="#FCF6FA" d="M190 184V147Q190 138 199 137L520 111V160Z"/>
<path fill="#555385" d="M194 158V146Q194 142 200 142L218 141V156ZM222 140 241 139V155L222 156ZM250 139 276 137V153L250 155ZM284 136 313 134V150L284 152ZM319 133 341 132V148L319 149ZM352 131 378 128V145L352 147ZM386 128 412 126V142L386 144ZM423 125 452 123V139L423 142ZM464 121 487 119V136L464 137ZM495 119 520 117V133L495 135Z"/>
<path stroke="#EB7493" stroke-width="6" d="M190 170 520 145"/><path d="M191 183 520 158" stroke="#7D78B3" stroke-width="5"/>
<g fill="#FFE6A4"><circle cx="197" cy="164" r="3"/><circle cx="235" cy="161" r="3"/></g>
<path fill="#55487F" d="M49 200Q53 180 73 184 74 167 95 172 103 153 120 164 135 154 148 167 170 153 184 179 202 177 207 191L520 167V200Z"/>
<path fill="#8F71B9" d="M415 200Q430 172 449 182 454 165 469 167 466 144 486 150 501 125 520 146V200Z"/>
<path fill="#EFA7C7" d="M407 0Q408 18 430 12 433 35 453 28 472 46 484 26 507 43 520 33V0ZM514 142Q489 131 489 154 461 143 459 166 445 159 438 174L520 168V144Z"/>
<path fill="#FFCBDC" d="M405 0Q425 24 448 7 471 37 490 7 510 23 520 8V0ZM456 88q10 9 15-6zM350 72q11 10 14-7zM307 105q6 9 13-2zM407 56q-11 8-16-4zM497 107q-10 10-14-5zM476 51q8 7 12-4z"/>
</svg>`))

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
