import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import App from './App.vue'
import router from './router'

describe('App shell', () => {
  beforeEach(async () => {
    // jsdom has no matchMedia; useTheme reads it on first render.
    window.matchMedia = ((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    })) as unknown as typeof window.matchMedia

    await router.push('/')
  })

  // Sessions leads because starting or resuming training is why the app gets opened.
  it('renders all five primary tabs, sessions first', () => {
    const wrapper = mount(App, { global: { plugins: [router] } })
    const labels = wrapper.findAll('.tabbar__label').map((n) => n.text())
    expect(labels).toEqual(['Sessions', 'Workouts', 'Movements', 'Log', 'Stats'])
  })

  it('lands on Sessions at /', () => {
    expect(router.currentRoute.value.name).toBe('sessions')
  })
})
