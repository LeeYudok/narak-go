package pdf

// glyphNames 는 글꼴 Encoding 의 글리프 이름과 글자를 잇는다(Adobe Glyph List 가운데
// 라틴·그리스·문장 부호·수학 기호). 한 글자 이름과 uniXXXX 꼴은 glyphText 가 푼다.
var glyphNames = map[string]string{
	"AE": "Æ", "Aacute": "Á", "Abreve": "Ă", "Acaron": "Ǎ", "Acircumflex": "Â", "Adieresis": "Ä",
	"Adotaccent": "Ȧ", "Agrave": "À", "Alpha": "Α", "Amacron": "Ā", "Aogonek": "Ą", "Aring": "Å",
	"Atilde": "Ã", "Bdotaccent": "Ḃ", "Beta": "Β", "Cacute": "Ć", "Ccaron": "Č", "Ccedilla": "Ç",
	"Ccircumflex": "Ĉ", "Cdotaccent": "Ċ", "Chi": "Χ", "Dcaron": "Ď", "Dcedilla": "Ḑ", "Dcroat": "Đ",
	"Ddotaccent": "Ḋ", "Delta": "Δ", "Eacute": "É", "Ebreve": "Ĕ", "Ecaron": "Ě", "Ecedilla": "Ȩ",
	"Ecircumflex": "Ê", "Edieresis": "Ë", "Edotaccent": "Ė", "Egrave": "È", "Emacron": "Ē", "Eng": "Ŋ",
	"Eogonek": "Ę", "Epsilon": "Ε", "Eta": "Η", "Eth": "Ð", "Etilde": "Ẽ", "Euro": "€", "Fdotaccent": "Ḟ",
	"Gacute": "Ǵ", "Gamma": "Γ", "Gbreve": "Ğ", "Gcaron": "Ǧ", "Gcedilla": "Ģ", "Gcircumflex": "Ĝ",
	"Gcommaaccent": "Ģ", "Gdotaccent": "Ġ", "Gmacron": "Ḡ", "Hbar": "Ħ", "Hcaron": "Ȟ", "Hcedilla": "Ḩ",
	"Hcircumflex": "Ĥ", "Hdieresis": "Ḧ", "Hdotaccent": "Ḣ", "Iacute": "Í", "Ibreve": "Ĭ", "Icaron": "Ǐ",
	"Icircumflex": "Î", "Idieresis": "Ï", "Idotaccent": "İ", "Igrave": "Ì", "Imacron": "Ī", "Iogonek": "Į",
	"Iota": "Ι", "Itilde": "Ĩ", "Jcircumflex": "Ĵ", "Kacute": "Ḱ", "Kappa": "Κ", "Kcaron": "Ǩ",
	"Kcedilla": "Ķ", "Kcommaaccent": "Ķ", "Lacute": "Ĺ", "Lambda": "Λ", "Lcaron": "Ľ", "Lcedilla": "Ļ",
	"Lcommaaccent": "Ļ", "Lslash": "Ł", "Macute": "Ḿ", "Mdotaccent": "Ṁ", "Mu": "Μ", "Nacute": "Ń",
	"Ncaron": "Ň", "Ncedilla": "Ņ", "Ncommaaccent": "Ņ", "Ndotaccent": "Ṅ", "Ngrave": "Ǹ", "Ntilde": "Ñ",
	"Nu": "Ν", "OE": "Œ", "Oacute": "Ó", "Obreve": "Ŏ", "Ocaron": "Ǒ", "Ocircumflex": "Ô", "Odieresis": "Ö",
	"Odotaccent": "Ȯ", "Ograve": "Ò", "Ohungarumlaut": "Ő", "Omacron": "Ō", "Omega": "Ω", "Omicron": "Ο",
	"Oogonek": "Ǫ", "Oslash": "Ø", "Otilde": "Õ", "Pacute": "Ṕ", "Pdotaccent": "Ṗ", "Phi": "Φ", "Pi": "Π",
	"Psi": "Ψ", "Racute": "Ŕ", "Rcaron": "Ř", "Rcedilla": "Ŗ", "Rcommaaccent": "Ŗ", "Rdotaccent": "Ṙ",
	"Rho": "Ρ", "Sacute": "Ś", "Scaron": "Š", "Scedilla": "Ş", "Scircumflex": "Ŝ", "Scommaaccent": "Ș",
	"Sdotaccent": "Ṡ", "Sigma": "Σ", "Tau": "Τ", "Tbar": "Ŧ", "Tcaron": "Ť", "Tcedilla": "Ţ",
	"Tcommaaccent": "Ț", "Tdotaccent": "Ṫ", "Theta": "Θ", "Thorn": "Þ", "Uacute": "Ú", "Ubreve": "Ŭ",
	"Ucaron": "Ǔ", "Ucircumflex": "Û", "Udieresis": "Ü", "Ugrave": "Ù", "Uhungarumlaut": "Ű", "Umacron": "Ū",
	"Uogonek": "Ų", "Upsilon": "Υ", "Uring": "Ů", "Utilde": "Ũ", "Vtilde": "Ṽ", "Wacute": "Ẃ",
	"Wcircumflex": "Ŵ", "Wdieresis": "Ẅ", "Wdotaccent": "Ẇ", "Wgrave": "Ẁ", "Xdieresis": "Ẍ",
	"Xdotaccent": "Ẋ", "Xi": "Ξ", "Yacute": "Ý", "Ycircumflex": "Ŷ", "Ydieresis": "Ÿ", "Ydotaccent": "Ẏ",
	"Ygrave": "Ỳ", "Ymacron": "Ȳ", "Ytilde": "Ỹ", "Zacute": "Ź", "Zcaron": "Ž", "Zcircumflex": "Ẑ",
	"Zdotaccent": "Ż", "Zeta": "Ζ", "aacute": "á", "abreve": "ă", "acaron": "ǎ", "acircumflex": "â",
	"acute": "´", "adieresis": "ä", "adotaccent": "ȧ", "ae": "æ", "agrave": "à", "alpha": "α", "amacron": "ā",
	"ampersand": "&", "angbracketleft": "⟨", "angbracketright": "⟩", "angle": "∠", "aogonek": "ą",
	"approxequal": "≈", "aring": "å", "arrowboth": "↔", "arrowdblboth": "⇔", "arrowdblleft": "⇐",
	"arrowdblright": "⇒", "arrowdown": "↓", "arrowleft": "←", "arrowright": "→", "arrowup": "↑",
	"asciicircum": "^", "asciitilde": "~", "asterisk": "*", "asteriskmath": "∗", "at": "@", "atilde": "ã",
	"backslash": "\\", "bar": "|", "bdotaccent": "ḃ", "beta": "β", "blacksquare": "■",
	"blacktriangleright": "▶", "braceleft": "{", "braceright": "}", "bracketleft": "[", "bracketright": "]",
	"breve": "˘", "brokenbar": "¦", "bullet": "•", "cacute": "ć", "caron": "ˇ", "ccaron": "č",
	"ccedilla": "ç", "ccircumflex": "ĉ", "cdotaccent": "ċ", "cedilla": "¸", "cent": "¢", "checkmark": "✓",
	"chi": "χ", "circle": "○", "circlemultiply": "⊗", "circleplus": "⊕", "circumflex": "ˆ", "colon": ":",
	"comma": ",", "congruent": "≅", "copyright": "©", "currency": "¤", "dagger": "†", "daggerdbl": "‡",
	"dcaron": "ď", "dcedilla": "ḑ", "dcroat": "đ", "ddotaccent": "ḋ", "degree": "°", "delta": "δ",
	"dieresis": "¨", "divide": "÷", "dollar": "$", "dotaccent": "˙", "dotlessi": "ı", "dotmath": "⋅",
	"eacute": "é", "ebreve": "ĕ", "ecaron": "ě", "ecedilla": "ȩ", "ecircumflex": "ê", "edieresis": "ë",
	"edotaccent": "ė", "egrave": "è", "eight": "8", "element": "∈", "ellipsis": "…", "emacron": "ē",
	"emdash": "—", "emptyset": "∅", "endash": "–", "eng": "ŋ", "eogonek": "ę", "epsilon": "ε",
	"epsilon1": "ϵ", "equal": "=", "equivalence": "≡", "eta": "η", "eth": "ð", "etilde": "ẽ", "exclam": "!",
	"exclamdown": "¡", "existential": "∃", "fdotaccent": "ḟ", "ff": "ff", "ffi": "ffi", "ffl": "ffl",
	"fi": "fi", "filledbox": "■", "filledcircle": "●", "five": "5", "fl": "fl", "florin": "ƒ", "four": "4",
	"fraction": "⁄", "gacute": "ǵ", "gamma": "γ", "gbreve": "ğ", "gcaron": "ǧ", "gcedilla": "ģ",
	"gcircumflex": "ĝ", "gcommaaccent": "ģ", "gdotaccent": "ġ", "germandbls": "ß", "gmacron": "ḡ",
	"gradient": "∇", "grave": "`", "greater": ">", "greaterequal": "≥", "guillemotleft": "«",
	"guillemotright": "»", "guilsinglleft": "‹", "guilsinglright": "›", "hbar": "ħ", "hcaron": "ȟ",
	"hcedilla": "ḩ", "hcircumflex": "ĥ", "hdieresis": "ḧ", "hdotaccent": "ḣ", "hungarumlaut": "˝",
	"hyphen": "-", "iacute": "í", "ibreve": "ĭ", "icaron": "ǐ", "icircumflex": "î", "idieresis": "ï",
	"igrave": "ì", "imacron": "ī", "infinity": "∞", "integral": "∫", "intersection": "∩", "iogonek": "į",
	"iota": "ι", "itilde": "ĩ", "jcaron": "ǰ", "jcircumflex": "ĵ", "kacute": "ḱ", "kappa": "κ", "kcaron": "ǩ",
	"kcedilla": "ķ", "kcommaaccent": "ķ", "lacute": "ĺ", "lambda": "λ", "lcaron": "ľ", "lcedilla": "ļ",
	"lcommaaccent": "ļ", "less": "<", "lessequal": "≤", "logicaland": "∧", "logicalnot": "¬",
	"logicalor": "∨", "lozenge": "◊", "lslash": "ł", "macron": "¯", "macute": "ḿ", "mdotaccent": "ṁ",
	"middot": "·", "minus": "−", "minute": "′", "mu": "µ", "multiply": "×", "nacute": "ń", "nbspace": " ",
	"ncaron": "ň", "ncedilla": "ņ", "ncommaaccent": "ņ", "ndotaccent": "ṅ", "ngrave": "ǹ", "nine": "9",
	"nonbreakingspace": " ", "notelement": "∉", "notequal": "≠", "ntilde": "ñ", "nu": "ν", "numbersign": "#",
	"oacute": "ó", "obreve": "ŏ", "ocaron": "ǒ", "ocircumflex": "ô", "odieresis": "ö", "odotaccent": "ȯ",
	"oe": "œ", "ogonek": "˛", "ograve": "ò", "ohungarumlaut": "ő", "omacron": "ō", "omega": "ω",
	"omicron": "ο", "one": "1", "onehalf": "½", "onequarter": "¼", "onesuperior": "¹", "oogonek": "ǫ",
	"ordfeminine": "ª", "ordmasculine": "º", "oslash": "ø", "otilde": "õ", "pacute": "ṕ", "paragraph": "¶",
	"parenleft": "(", "parenright": ")", "partialdiff": "∂", "pdotaccent": "ṗ", "percent": "%", "period": ".",
	"periodcentered": "·", "perpendicular": "⊥", "perthousand": "‰", "phi": "φ", "phi1": "ϕ", "pi": "π",
	"pi1": "ϖ", "plus": "+", "plusminus": "±", "prime": "′", "product": "∏", "propersubset": "⊂",
	"propersuperset": "⊃", "proportional": "∝", "psi": "ψ", "question": "?", "questiondown": "¿",
	"quotedbl": "\"", "quotedblbase": "„", "quotedblleft": "“", "quotedblright": "”", "quoteleft": "‘",
	"quoteright": "’", "quotesinglbase": "‚", "quotesingle": "'", "racute": "ŕ", "radical": "√",
	"rcaron": "ř", "rcedilla": "ŗ", "rcommaaccent": "ŗ", "rdotaccent": "ṙ", "reflexsubset": "⊆",
	"reflexsuperset": "⊇", "registered": "®", "rho": "ρ", "rho1": "ϱ", "ring": "˚", "sacute": "ś",
	"scaron": "š", "scedilla": "ş", "scircumflex": "ŝ", "scommaaccent": "ș", "sdotaccent": "ṡ", "second": "″",
	"section": "§", "semicolon": ";", "seven": "7", "sfthyphen": "-", "sigma": "σ", "sigma1": "ς",
	"similar": "∼", "six": "6", "slash": "/", "space": " ", "square": "□", "star": "★", "sterling": "£",
	"summation": "∑", "tau": "τ", "tbar": "ŧ", "tcaron": "ť", "tcedilla": "ţ", "tcommaaccent": "ț",
	"tdieresis": "ẗ", "tdotaccent": "ṫ", "therefore": "∴", "theta": "θ", "theta1": "ϑ", "thorn": "þ",
	"three": "3", "threequarters": "¾", "threesuperior": "³", "tilde": "˜", "trademark": "™",
	"triangleright": "▷", "two": "2", "twosuperior": "²", "uacute": "ú", "ubreve": "ŭ", "ucaron": "ǔ",
	"ucircumflex": "û", "udieresis": "ü", "ugrave": "ù", "uhungarumlaut": "ű", "umacron": "ū",
	"underscore": "_", "union": "∪", "universal": "∀", "uogonek": "ų", "upsilon": "υ", "uring": "ů",
	"utilde": "ũ", "vtilde": "ṽ", "wacute": "ẃ", "wcircumflex": "ŵ", "wdieresis": "ẅ", "wdotaccent": "ẇ",
	"wgrave": "ẁ", "wring": "ẘ", "xdieresis": "ẍ", "xdotaccent": "ẋ", "xi": "ξ", "yacute": "ý",
	"ycircumflex": "ŷ", "ydieresis": "ÿ", "ydotaccent": "ẏ", "yen": "¥", "ygrave": "ỳ", "ymacron": "ȳ",
	"yring": "ẙ", "ytilde": "ỹ", "zacute": "ź", "zcaron": "ž", "zcircumflex": "ẑ", "zdotaccent": "ż",
	"zero": "0", "zeta": "ζ",
}

// winAnsiHigh 는 WinAnsiEncoding 의 0x80..0xFF 글자다.
const winAnsiHigh = "" +
	"€•‚ƒ„…†‡ˆ‰Š‹Œ•Ž••‘’“”•–—˜™š›œ•žŸ" +
	" ¡¢£¤¥¦§¨©ª«¬-®¯°±²³´µ¶·¸¹º»¼½¾¿" +
	"ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞß" +
	"àáâãäåæçèéêëìíîïðñòóôõö÷øùúûüýþÿ"

// macRomanHigh 는 MacRomanEncoding 의 0x80..0xFF 글자다.
const macRomanHigh = "" +
	"ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü" +
	"†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø" +
	"¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ" +
	"‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔ\x00ÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ"

// standardHigh 는 StandardEncoding 의 0x80..0xFF 글자다. fi·fl(0xAE·0xAF)은 두 글자라 비운다.
const standardHigh = "" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00¡¢£⁄¥ƒ§¤'“«‹›\x00\x00\x00–†‡·\x00¶•‚„”»…‰\x00¿" +
	"\x00`´ˆ˜¯˘˙¨\x00˚¸\x00˝˛ˇ—\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00Æ\x00ª\x00\x00\x00\x00ŁØŒº\x00\x00\x00\x00\x00æ\x00\x00\x00ı\x00\x00łøœß\x00\x00\x00\x00"
