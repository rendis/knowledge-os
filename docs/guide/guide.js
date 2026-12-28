const spanish = new URLSearchParams(location.search).get("lang") === "es"
const lang = spanish ? "es" : "en"
document.documentElement.lang = lang
document.querySelector(`.languages [hreflang="${lang}"]`).setAttribute("aria-current", "page")
if (spanish) {
  document.title = "knowledge-os · Pregunta a tu agente. Guarda lo que aprende."
  document.querySelectorAll("[data-es]").forEach(element => {
    element.textContent = element.dataset.es
  })
  document.querySelectorAll('a[href="https://rendis.github.io/agent-railguard/"]').forEach(link => { link.search = "lang=es" })
  document.querySelector('meta[name="description"]').content = document.querySelector(".hero p").textContent
}

const copies = document.querySelectorAll(".copy")
const statusMessage = document.querySelector('[role="status"]')
if (spanish) copies.forEach(copy => { copy.ariaLabel = "Copiar comando" })

for (const copy of copies) {
  let timeout
  copy.addEventListener("click", async () => {
    clearTimeout(timeout)
    try {
      await navigator.clipboard.writeText(copy.previousElementSibling.textContent)
      copy.classList.add("copied")
      statusMessage.textContent = spanish ? "Copiado" : "Copied"
    } catch {
      statusMessage.textContent = spanish ? "Copia el comando manualmente." : "Copy the command manually."
      statusMessage.classList.remove("sr-only")
    }
    timeout = setTimeout(() => {
      copy.classList.remove("copied")
      statusMessage.textContent = ""
      statusMessage.classList.add("sr-only")
    }, 1800)
  })
}

const menu = document.querySelector("#menu")
const links = document.querySelector("#links")
const tour = document.querySelector("#workflow")
const track = document.querySelector(".track")
const stops = Array.from(track.querySelectorAll("button"))
const panels = stops.map(stop => document.getElementById(stop.getAttribute("aria-controls")))
const back = document.querySelector("#back")
const next = document.querySelector("#next")
const play = document.querySelector("#play")
const languages = document.querySelectorAll(".languages a")
let current = 0
let timer

if (spanish) {
  menu.ariaLabel = "Menú"
  track.ariaLabel = "Muelles"
}

function toggleMenu(open) {
  menu.setAttribute("aria-expanded", String(open))
}

menu.addEventListener("click", () => toggleMenu(menu.getAttribute("aria-expanded") !== "true"))
document.addEventListener("click", event => {
  if (!menu.contains(event.target)) toggleMenu(false)
})
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && menu.getAttribute("aria-expanded") === "true") {
    toggleMenu(false)
    menu.focus()
  }
})

function updateLinks() {
  links.firstElementChild.hash = stops[current].dataset.stop || tour.id
  languages.forEach(link => { link.hash = location.hash })
}

function showStop(index) {
  current = index
  track.style.setProperty("--stop", index)
  stops.forEach((stop, i) => {
    panels[i].inert = i !== index
    if (i === index) stop.setAttribute("aria-current", "step")
    else stop.removeAttribute("aria-current")
  })
  back.disabled = index === 0
  document.querySelector("#position").textContent = `0${index + 1} / 0${stops.length}`
  next.firstElementChild.textContent = index === stops.length - 1
    ? (spanish ? "Repetir" : "Replay")
    : (spanish ? "Siguiente" : "Next")
  updateLinks()
}

function pause() {
  clearInterval(timer)
  timer = undefined
  play.firstElementChild.textContent = "▶"
  play.lastElementChild.textContent = spanish ? "Reproducir" : "Play tour"
}

function move(index, automatic = false) {
  if (!automatic || index === stops.length - 1) pause()
  const hash = "#" + (stops[index].dataset.stop || tour.id)
  if (hash !== location.hash) {
    if (automatic) history.replaceState(null, "", hash)
    else history.pushState(null, "", hash)
  }
  showStop(index)
  if (!automatic) alignTour()
}

function alignTour() {
  const bounds = tour.getBoundingClientRect()
  if (bounds.top < 0 || bounds.bottom > innerHeight) tour.scrollIntoView()
}

stops.forEach((stop, index) => {
  stop.style.setProperty("--station", index)
  stop.addEventListener("click", () => move(index))
  stop.addEventListener("keydown", event => {
    const destination = {
      ArrowLeft: Math.max(0, index - 1),
      ArrowRight: Math.min(stops.length - 1, index + 1),
      Home: 0,
      End: stops.length - 1,
    }[event.key]
    if (destination === undefined) return
    event.preventDefault()
    move(destination)
    stops[destination].focus({ preventScroll: true })
  })
})
back.addEventListener("click", () => move(current - 1))
next.addEventListener("click", () => move((current + 1) % stops.length))
play.addEventListener("click", () => {
  if (timer) return pause()
  alignTour()
  if (current === stops.length - 1) move(0)
  play.firstElementChild.textContent = "Ⅱ"
  play.lastElementChild.textContent = spanish ? "Pausar" : "Pause"
  timer = setInterval(() => move(current + 1, true), 8000)
})
document.addEventListener("visibilitychange", () => {
  if (document.hidden) pause()
})
new IntersectionObserver(([entry]) => {
  if (!entry.isIntersecting) pause()
}).observe(tour)

function visit() {
  pause()
  const hash = location.hash.slice(1)
  const index = stops.findIndex(stop => (stop.dataset.stop || tour.id) === hash)
  if (index >= 0) showStop(index)
  updateLinks()
}

window.addEventListener("hashchange", visit)
visit()
