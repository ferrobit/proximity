import { blend, contrast, formatColor, parseColor, raiseSider } from './vscode.js'

export const designGroups = [
  { key: 'primer', title: 'Primer', category: 'design', source: 'https://primer.style/foundations/color', license: 'MIT' },
  { key: 'material', title: 'Material Design 3', category: 'design', source: 'https://m3.material.io/styles/color/roles', license: 'Apache-2.0' },
  { key: 'fluent', title: 'Fluent 2', category: 'design', source: 'https://fluent2.microsoft.design/color-tokens', license: 'MIT' },
  { key: 'apple', title: 'Human Interface', category: 'design', source: 'https://developer.apple.com/design/human-interface-guidelines/color', license: 'guidelines' },
  { key: 'atlassian', title: 'Atlassian', category: 'design', source: 'https://atlassian.design/foundations/color', license: 'Apache-2.0' },
  { key: 'geist', title: 'Geist', category: 'design', source: 'https://vercel.com/geist/colors', license: 'guidelines' },
  { key: 'catppuccin', title: 'Catppuccin', category: 'community', source: 'https://github.com/catppuccin/palette', license: 'MIT' },
  { key: 'rose-pine', title: 'Rosé Pine', category: 'community', source: 'https://rosepinetheme.com/palette', license: 'MIT' },
  { key: 'nord', title: 'Nord', category: 'community', source: 'https://www.nordtheme.com/docs/colors-and-palettes', license: 'MIT' },
  { key: 'dracula', title: 'Dracula', category: 'community', source: 'https://draculatheme.com/spec', license: 'MIT' },
  { key: 'tokyo-night', title: 'Tokyo Night', category: 'community', source: 'https://github.com/folke/tokyonight.nvim', license: 'Apache-2.0' },
  { key: 'facebook', title: 'Facebook style', category: 'social' },
  { key: 'x', title: 'X style', category: 'social' },
  { key: 'linkedin', title: 'LinkedIn style', category: 'social' }
]

const fonts = {
  system: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans", Helvetica, Arial, sans-serif',
  apple: '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Helvetica Neue", Helvetica, Arial, sans-serif',
  fluent: '"Segoe UI Variable", "Segoe UI", -apple-system, BlinkMacSystemFont, Roboto, "Helvetica Neue", sans-serif',
  material: 'Roboto, "Google Sans", "Noto Sans", -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  atlassian: '"Atlassian Sans", ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", Ubuntu, "Helvetica Neue", sans-serif',
  geist: 'Geist, Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif',
  inter: 'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", sans-serif',
  x: '"Chirp", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif'
}

const primerLight = { red: '#d1242f', orange: '#bc4c00', yellow: '#9a6700', green: '#1a7f37', cyan: '#1b7c83', blue: '#0969da', purple: '#8250df', pink: '#bf3989', comment: '#59636e' }
const primerDark = { red: '#ff7b72', orange: '#ffa657', yellow: '#d29922', green: '#7ee787', cyan: '#56d4dd', blue: '#79c0ff', purple: '#d2a8ff', pink: '#ff9bce', comment: '#9198a1' }
const appleLight = { red: '#ff3b30', orange: '#ff9500', yellow: '#ffcc00', green: '#34c759', cyan: '#30b0c7', blue: '#007aff', purple: '#af52de', pink: '#ff2d55', comment: '#8a8a8e' }
const appleDark = { red: '#ff453a', orange: '#ff9f0a', yellow: '#ffd60a', green: '#30d158', cyan: '#40c8e0', blue: '#0a84ff', purple: '#bf5af2', pink: '#ff375f', comment: '#98989f' }
const xAccents = { red: '#f4212e', orange: '#ff7a00', yellow: '#ffd400', green: '#00ba7c', cyan: '#1d9bf0', blue: '#1d9bf0', purple: '#7856ff', pink: '#f91880' }

export const designPalettes = [
  {
    group: 'primer', key: 'light', name: 'Primer Light', dark: false, font: fonts.system, radius: 6,
    surface: '#ffffff', layout: '#f6f8fa', elevated: '#ffffff', text: '#1f2328', muted: '#59636e', border: '#d1d9e0', divider: '#d1d9e0b3',
    primary: '#0969da', link: '#0969da', success: '#1a7f37', warning: '#9a6700', error: '#d1242f', info: '#0969da',
    header: '#f6f8fa', headerText: '#1f2328', headerMuted: '#59636e', headerBorder: '#d1d9e0',
    sider: '#ffffff', siderText: '#1f2328', selected: '#818b981f', selectedText: '#1f2328', hover: '#818b9814', accents: primerLight
  },
  {
    group: 'primer', key: 'dark', name: 'Primer Dark', dark: true, font: fonts.system, radius: 6,
    surface: '#0d1117', layout: '#010409', elevated: '#151b23', text: '#f0f6fc', muted: '#9198a1', border: '#3d444d', divider: '#3d444db3',
    primary: '#1f6feb', link: '#4493f8', success: '#3fb950', warning: '#d29922', error: '#f85149', info: '#4493f8',
    header: '#010409', headerText: '#f0f6fc', headerMuted: '#9198a1', headerBorder: '#3d444d',
    sider: '#010409', siderText: '#f0f6fc', selected: '#656c7633', selectedText: '#f0f6fc', hover: '#656c761a', accents: primerDark
  },
  {
    group: 'primer', key: 'dark-dimmed', name: 'Primer Dark Dimmed', dark: true, font: fonts.system, radius: 6,
    surface: '#212830', layout: '#151b23', elevated: '#262c36', text: '#d1d7e0', muted: '#9198a1', border: '#3d444d', divider: '#3d444db3',
    primary: '#316dca', link: '#478be6', success: '#57ab5a', warning: '#c69026', error: '#e5534b', info: '#478be6',
    header: '#151b23', headerText: '#d1d7e0', headerMuted: '#9198a1', headerBorder: '#3d444d',
    sider: '#151b23', siderText: '#d1d7e0', selected: '#656c7633', selectedText: '#d1d7e0', hover: '#656c761a',
    accents: { red: '#f47067', orange: '#f69d50', yellow: '#c69026', green: '#8ddb8c', cyan: '#96d0ff', blue: '#6cb6ff', purple: '#dcbdfb', pink: '#fc8dc7', comment: '#9198a1' }
  },
  {
    group: 'material', key: 'light', name: 'Material 3 Light', dark: false, font: fonts.material, radius: 12, buttonRadius: 20, menuRadius: 28,
    surface: '#fef7ff', layout: '#f3edf7', elevated: '#f7f2fa', text: '#1d1b20', muted: '#49454f', border: '#79747e', divider: '#cac4d0',
    primary: '#6750a4', link: '#6750a4', success: '#386a20', warning: '#7d5700', error: '#b3261e', info: '#6750a4',
    header: '#f3edf7', headerText: '#1d1b20', headerMuted: '#49454f',
    sider: '#f3edf7', siderText: '#49454f', selected: '#e8def8', selectedText: '#1d192b', hover: '#1d1b2014',
    accents: { red: '#b3261e', orange: '#8b5000', yellow: '#7d5700', green: '#386a20', cyan: '#006a6a', blue: '#0061a4', purple: '#6750a4', pink: '#7d5260', comment: '#79747e' }
  },
  {
    group: 'material', key: 'dark', name: 'Material 3 Dark', dark: true, font: fonts.material, radius: 12, buttonRadius: 20, menuRadius: 28,
    surface: '#211f26', layout: '#141218', elevated: '#2b2930', text: '#e6e0e9', muted: '#cac4d0', border: '#938f99', divider: '#49454f',
    primary: '#d0bcff', onPrimary: '#381e72', link: '#d0bcff', success: '#9cd67d', warning: '#f7bd48', error: '#f2b8b5', info: '#d0bcff',
    header: '#1d1b20', headerText: '#e6e0e9', headerMuted: '#cac4d0',
    sider: '#1d1b20', siderText: '#cac4d0', selected: '#4a4458', selectedText: '#e8def8', hover: '#e6e0e914',
    accents: { red: '#f2b8b5', orange: '#ffb870', yellow: '#f7bd48', green: '#9cd67d', cyan: '#4cdada', blue: '#9ecaff', purple: '#d0bcff', pink: '#efb8c8', comment: '#938f99' }
  },
  {
    group: 'fluent', key: 'light', name: 'Fluent 2 Light', dark: false, font: fonts.fluent, radius: 4,
    surface: '#ffffff', layout: '#f5f5f5', elevated: '#ffffff', text: '#242424', muted: '#616161', border: '#d1d1d1', divider: '#e0e0e0',
    primary: '#0f6cbd', link: '#115ea3', success: '#0e700e', warning: '#bc4b09', error: '#bc2f32', info: '#0f6cbd',
    header: '#ebebeb', headerText: '#242424', headerMuted: '#616161',
    sider: '#fafafa', siderText: '#424242', selected: '#ebf3fc', selectedText: '#0f6cbd', hover: '#f0f0f0',
    accents: { red: '#bc2f32', orange: '#c43501', yellow: '#817400', green: '#0e700e', cyan: '#00666d', blue: '#0f6cbd', purple: '#5c2e91', pink: '#af33a1', comment: '#707070' }
  },
  {
    group: 'fluent', key: 'dark', name: 'Fluent 2 Dark', dark: true, font: fonts.fluent, radius: 4,
    surface: '#292929', layout: '#1f1f1f', elevated: '#333333', text: '#ffffff', muted: '#adadad', border: '#666666', divider: '#525252',
    primary: '#115ea3', link: '#479ef5', success: '#54b054', warning: '#f7630c', error: '#e37d80', info: '#479ef5',
    header: '#141414', headerText: '#ffffff', headerMuted: '#adadad',
    sider: '#1f1f1f', siderText: '#d6d6d6', selected: '#082338', selectedText: '#479ef5', hover: '#383838',
    accents: { red: '#e37d80', orange: '#e9835e', yellow: '#feee66', green: '#54b054', cyan: '#9bd9db', blue: '#479ef5', purple: '#c6b1de', pink: '#da7ed0', comment: '#8a8a8a' }
  },
  {
    group: 'apple', key: 'light', name: 'Human Interface Light', dark: false, font: fonts.apple, radius: 10, buttonRadius: 8,
    surface: '#ffffff', layout: '#f2f2f7', elevated: '#ffffff', text: '#1d1d1f', muted: '#6e6e73', border: '#c6c6c8', divider: '#e5e5ea',
    primary: '#007aff', link: '#007aff', success: '#34c759', warning: '#ff9500', error: '#ff3b30', info: '#007aff',
    header: '#f9f9f9', headerText: '#1d1d1f', headerMuted: '#6e6e73', headerBorder: '#d8d8dc',
    sider: '#f2f2f7', siderText: '#1d1d1f', selected: '#007aff', selectedText: '#ffffff', hover: '#e5e5ea', accents: appleLight
  },
  {
    group: 'apple', key: 'dark', name: 'Human Interface Dark', dark: true, font: fonts.apple, radius: 10, buttonRadius: 8,
    surface: '#1c1c1e', layout: '#000000', elevated: '#2c2c2e', text: '#f5f5f7', muted: '#98989f', border: '#38383a', divider: '#2c2c2e',
    primary: '#0a84ff', link: '#0a84ff', success: '#30d158', warning: '#ff9f0a', error: '#ff453a', info: '#0a84ff',
    header: '#1c1c1e', headerText: '#f5f5f7', headerMuted: '#98989f', headerBorder: '#38383a',
    sider: '#1c1c1e', siderText: '#f5f5f7', selected: '#0a84ff', selectedText: '#ffffff', hover: '#2c2c2e', accents: appleDark
  },
  {
    group: 'atlassian', key: 'light', name: 'Atlassian Light', dark: false, font: fonts.atlassian, radius: 4,
    surface: '#ffffff', layout: '#f8f8f8', elevated: '#ffffff', text: '#292a2e', muted: '#505258', border: '#0b120e24', divider: '#0b120e14',
    primary: '#1868db', link: '#1868db', success: '#4c6b1f', warning: '#9e4c00', error: '#ae2e24', info: '#1868db',
    header: '#ffffff', headerText: '#292a2e', headerMuted: '#505258', headerBorder: '#0b120e24',
    sider: '#ffffff', siderText: '#505258', selected: '#e9f2fe', selectedText: '#1868db', hover: '#0515240f',
    accents: { red: '#ae2e24', orange: '#9e4c00', yellow: '#7f5f01', green: '#4c6b1f', cyan: '#206a83', blue: '#1868db', purple: '#803fa5', pink: '#943d73', comment: '#6b6e76' }
  },
  {
    group: 'atlassian', key: 'dark', name: 'Atlassian Dark', dark: true, font: fonts.atlassian, radius: 4,
    surface: '#1f1f21', layout: '#18191a', elevated: '#2b2c2f', text: '#cecfd2', muted: '#a9abaf', border: '#e3e4f21f', divider: '#e3e4f214',
    primary: '#669df1', onPrimary: '#1f1f21', link: '#669df1', success: '#b3df72', warning: '#fbc828', error: '#fd9891', info: '#669df1',
    header: '#1f1f21', headerText: '#cecfd2', headerMuted: '#a9abaf', headerBorder: '#e3e4f21f',
    sider: '#1f1f21', siderText: '#a9abaf', selected: '#1c2b42', selectedText: '#669df1', hover: '#ceced912',
    accents: { red: '#fd9891', orange: '#fba66d', yellow: '#fbc828', green: '#b3df72', cyan: '#9dd9ee', blue: '#8fb8f6', purple: '#d8a0f7', pink: '#fdd0ec', comment: '#96999e' }
  },
  {
    group: 'geist', key: 'light', name: 'Geist Light', dark: false, font: fonts.geist, radius: 6,
    surface: '#ffffff', layout: '#fafafa', elevated: '#ffffff', text: '#171717', muted: '#4d4d4d', border: '#ebebeb', divider: '#ebebeb',
    primary: '#171717', link: '#0068d6', success: '#297c3b', warning: '#a35200', error: '#cb2a2f', info: '#0068d6',
    header: '#ffffff', headerText: '#171717', headerMuted: '#666666', headerBorder: '#ebebeb',
    sider: '#fafafa', siderText: '#4d4d4d', selected: '#ebebeb', selectedText: '#171717', hover: '#f2f2f2',
    accents: { red: '#cb2a2f', orange: '#a35200', yellow: '#a35200', green: '#297c3b', cyan: '#00828d', blue: '#0068d6', purple: '#7d00cc', pink: '#c41562', comment: '#8f8f8f' }
  },
  {
    group: 'geist', key: 'dark', name: 'Geist Dark', dark: true, font: fonts.geist, radius: 6,
    surface: '#0a0a0a', layout: '#000000', elevated: '#1a1a1a', text: '#ededed', muted: '#a1a1a1', border: '#2e2e2e', divider: '#1f1f1f',
    primary: '#ededed', onPrimary: '#0a0a0a', link: '#52a8ff', success: '#62c073', warning: '#ffb224', error: '#ff6166', info: '#52a8ff',
    header: '#000000', headerText: '#ededed', headerMuted: '#a1a1a1', headerBorder: '#2e2e2e',
    sider: '#000000', siderText: '#a1a1a1', selected: '#1f1f1f', selectedText: '#ededed', hover: '#1a1a1a',
    accents: { red: '#ff6166', orange: '#ff990a', yellow: '#ffb224', green: '#62c073', cyan: '#0ac7b4', blue: '#52a8ff', purple: '#bf7af0', pink: '#f75f8f', comment: '#878787' }
  },
  {
    group: 'catppuccin', key: 'latte', name: 'Catppuccin Latte', dark: false, font: fonts.inter, radius: 8,
    surface: '#eff1f5', layout: '#e6e9ef', elevated: '#eff1f5', text: '#4c4f69', muted: '#6c6f85', border: '#bcc0cc', divider: '#ccd0da',
    primary: '#8839ef', link: '#1e66f5', success: '#40a02b', warning: '#df8e1d', error: '#d20f39', info: '#1e66f5',
    header: '#dce0e8', headerText: '#4c4f69', headerMuted: '#6c6f85',
    sider: '#e6e9ef', siderText: '#5c5f77', selected: '#ccd0da', selectedText: '#8839ef', hover: '#dce0e8',
    accents: { red: '#d20f39', orange: '#fe640b', yellow: '#df8e1d', green: '#40a02b', cyan: '#179299', blue: '#1e66f5', purple: '#8839ef', pink: '#ea76cb', comment: '#8c8fa1' }
  },
  {
    group: 'catppuccin', key: 'mocha', name: 'Catppuccin Mocha', dark: true, font: fonts.inter, radius: 8,
    surface: '#1e1e2e', layout: '#181825', elevated: '#313244', text: '#cdd6f4', muted: '#a6adc8', border: '#45475a', divider: '#313244',
    primary: '#cba6f7', onPrimary: '#11111b', link: '#89b4fa', success: '#a6e3a1', warning: '#f9e2af', error: '#f38ba8', info: '#89b4fa',
    header: '#11111b', headerText: '#cdd6f4', headerMuted: '#a6adc8',
    sider: '#181825', siderText: '#bac2de', selected: '#313244', selectedText: '#cba6f7', hover: '#1e1e2e',
    accents: { red: '#f38ba8', orange: '#fab387', yellow: '#f9e2af', green: '#a6e3a1', cyan: '#94e2d5', blue: '#89b4fa', purple: '#cba6f7', pink: '#f5c2e7', comment: '#7f849c' }
  },
  {
    group: 'rose-pine', key: 'dawn', name: 'Rosé Pine Dawn', dark: false, font: fonts.inter, radius: 8,
    surface: '#fffaf3', layout: '#faf4ed', elevated: '#fffaf3', text: '#575279', muted: '#797593', border: '#dfdad9', divider: '#f2e9e1',
    primary: '#286983', link: '#286983', success: '#56949f', warning: '#ea9d34', error: '#b4637a', info: '#907aa9',
    header: '#f2e9e1', headerText: '#575279', headerMuted: '#797593',
    sider: '#faf4ed', siderText: '#575279', selected: '#dfdad9', selectedText: '#286983', hover: '#f4ede8',
    accents: { red: '#b4637a', orange: '#d7827e', yellow: '#ea9d34', green: '#56949f', cyan: '#56949f', blue: '#286983', purple: '#907aa9', pink: '#d7827e', comment: '#9893a5' }
  },
  {
    group: 'rose-pine', key: 'main', name: 'Rosé Pine', dark: true, font: fonts.inter, radius: 8,
    surface: '#1f1d2e', layout: '#191724', elevated: '#26233a', text: '#e0def4', muted: '#908caa', border: '#403d52', divider: '#26233a',
    primary: '#c4a7e7', onPrimary: '#191724', link: '#9ccfd8', success: '#9ccfd8', warning: '#f6c177', error: '#eb6f92', info: '#c4a7e7',
    header: '#191724', headerText: '#e0def4', headerMuted: '#908caa', headerBorder: '#26233a',
    sider: '#191724', siderText: '#908caa', selected: '#26233a', selectedText: '#ebbcba', hover: '#21202e',
    accents: { red: '#eb6f92', orange: '#ebbcba', yellow: '#f6c177', green: '#9ccfd8', cyan: '#9ccfd8', blue: '#31748f', purple: '#c4a7e7', pink: '#ebbcba', comment: '#6e6a86' }
  },
  {
    group: 'nord', key: 'light', name: 'Nord Light', dark: false, font: fonts.inter, radius: 4,
    surface: '#ffffff', layout: '#eceff4', elevated: '#ffffff', text: '#2e3440', muted: '#4c566a', border: '#d8dee9', divider: '#e5e9f0',
    primary: '#5e81ac', link: '#5e81ac', success: '#a3be8c', warning: '#d08770', error: '#bf616a', info: '#81a1c1',
    header: '#2e3440', headerText: '#eceff4', headerMuted: '#d8dee9',
    sider: '#e5e9f0', siderText: '#3b4252', selected: '#d8dee9', selectedText: '#2e3440', hover: '#eceff4',
    accents: { red: '#bf616a', orange: '#d08770', yellow: '#ebcb8b', green: '#a3be8c', cyan: '#8fbcbb', blue: '#5e81ac', purple: '#b48ead', pink: '#b48ead', comment: '#4c566a' }
  },
  {
    group: 'nord', key: 'dark', name: 'Nord', dark: true, font: fonts.inter, radius: 4,
    surface: '#3b4252', layout: '#2e3440', elevated: '#434c5e', text: '#eceff4', muted: '#d8dee9', border: '#4c566a', divider: '#434c5e',
    primary: '#88c0d0', onPrimary: '#2e3440', link: '#88c0d0', success: '#a3be8c', warning: '#ebcb8b', error: '#bf616a', info: '#81a1c1',
    header: '#2e3440', headerText: '#eceff4', headerMuted: '#d8dee9', headerBorder: '#3b4252',
    sider: '#2e3440', siderText: '#d8dee9', selected: '#434c5e', selectedText: '#88c0d0', hover: '#3b4252',
    accents: { red: '#bf616a', orange: '#d08770', yellow: '#ebcb8b', green: '#a3be8c', cyan: '#8fbcbb', blue: '#81a1c1', purple: '#b48ead', pink: '#b48ead', comment: '#616e88' }
  },
  {
    group: 'dracula', key: 'alucard', name: 'Alucard', dark: false, font: fonts.inter, radius: 6,
    surface: '#fffbeb', layout: '#f5f0dc', elevated: '#fffbeb', text: '#1f1f1f', muted: '#6c664b', border: '#cfcfde', divider: '#e6e1cb',
    primary: '#644ac9', link: '#036a96', success: '#14710a', warning: '#846e15', error: '#cb3a2a', info: '#036a96',
    header: '#efe9d2', headerText: '#1f1f1f', headerMuted: '#6c664b',
    sider: '#f5f0dc', siderText: '#1f1f1f', selected: '#cfcfde', selectedText: '#644ac9', hover: '#ece6cf',
    accents: { red: '#cb3a2a', orange: '#a34d14', yellow: '#846e15', green: '#14710a', cyan: '#036a96', blue: '#036a96', purple: '#644ac9', pink: '#a3144d', comment: '#6c664b' }
  },
  {
    group: 'dracula', key: 'dark', name: 'Dracula', dark: true, font: fonts.inter, radius: 6,
    surface: '#282a36', layout: '#21222c', elevated: '#343746', text: '#f8f8f2', muted: '#bfbfb6', border: '#44475a', divider: '#343746',
    primary: '#bd93f9', onPrimary: '#21222c', link: '#8be9fd', success: '#50fa7b', warning: '#ffb86c', error: '#ff5555', info: '#8be9fd',
    header: '#191a21', headerText: '#f8f8f2', headerMuted: '#bfbfb6',
    sider: '#21222c', siderText: '#f8f8f2', selected: '#44475a', selectedText: '#ff79c6', hover: '#2d2f3d',
    accents: { red: '#ff5555', orange: '#ffb86c', yellow: '#f1fa8c', green: '#50fa7b', cyan: '#8be9fd', blue: '#8be9fd', purple: '#bd93f9', pink: '#ff79c6', comment: '#6272a4' }
  },
  {
    group: 'tokyo-night', key: 'day', name: 'Tokyo Night Day', dark: false, font: fonts.inter, radius: 6,
    surface: '#e1e2e7', layout: '#d0d5e3', elevated: '#e9e9ed', text: '#3760bf', muted: '#6172b0', border: '#b4b5b9', divider: '#c4c8da',
    primary: '#2e7de9', link: '#2e7de9', success: '#587539', warning: '#8c6c3e', error: '#f52a65', info: '#007197',
    header: '#e9e9ed', headerText: '#3760bf', headerMuted: '#6172b0', headerBorder: '#c4c8da',
    sider: '#d0d5e3', siderText: '#3760bf', selected: '#b7c1e3', selectedText: '#2e7de9', hover: '#c4c8da',
    accents: { red: '#f52a65', orange: '#b15c00', yellow: '#8c6c3e', green: '#587539', cyan: '#007197', blue: '#2e7de9', purple: '#9854f1', pink: '#9854f1', comment: '#848cb5' }
  },
  {
    group: 'tokyo-night', key: 'night', name: 'Tokyo Night', dark: true, font: fonts.inter, radius: 6,
    surface: '#1a1b26', layout: '#16161e', elevated: '#24283b', text: '#c0caf5', muted: '#a9b1d6', border: '#292e42', divider: '#232433',
    primary: '#7aa2f7', onPrimary: '#16161e', link: '#7dcfff', success: '#9ece6a', warning: '#e0af68', error: '#f7768e', info: '#7dcfff',
    header: '#16161e', headerText: '#c0caf5', headerMuted: '#a9b1d6', headerBorder: '#101014',
    sider: '#16161e', siderText: '#a9b1d6', selected: '#292e42', selectedText: '#7aa2f7', hover: '#1f2335',
    accents: { red: '#f7768e', orange: '#ff9e64', yellow: '#e0af68', green: '#9ece6a', cyan: '#7dcfff', blue: '#7aa2f7', purple: '#bb9af7', pink: '#ff007c', comment: '#565f89' }
  },
  {
    group: 'facebook', key: 'light', name: 'Facebook Light', dark: false, font: fonts.system, radius: 8, buttonRadius: 6,
    surface: '#ffffff', layout: '#f0f2f5', elevated: '#ffffff', text: '#050505', muted: '#65676b', border: '#ced0d4', divider: '#dadde1',
    primary: '#0866ff', link: '#0064d1', success: '#31a24c', warning: '#f7b928', error: '#e41e3f', info: '#0866ff',
    header: '#ffffff', headerText: '#050505', headerMuted: '#65676b', headerBorder: '#dadde1',
    sider: '#f0f2f5', siderText: '#050505', selected: '#dfe3ea', selectedText: '#0866ff', hover: '#e4e6e9',
    accents: { red: '#e41e3f', orange: '#f5533d', yellow: '#b07a00', green: '#31a24c', cyan: '#00a3a3', blue: '#0866ff', purple: '#8a3ffc', pink: '#e4405f', comment: '#65676b' }
  },
  {
    group: 'facebook', key: 'dark', name: 'Facebook Dark', dark: true, font: fonts.system, radius: 8, buttonRadius: 6,
    surface: '#242526', layout: '#18191a', elevated: '#3a3b3c', text: '#e4e6eb', muted: '#b0b3b8', border: '#3e4042', divider: '#3e4042',
    primary: '#2d88ff', link: '#4599ff', success: '#45bd62', warning: '#f7b928', error: '#f02849', info: '#2d88ff',
    header: '#242526', headerText: '#e4e6eb', headerMuted: '#b0b3b8', headerBorder: '#3e4042',
    sider: '#18191a', siderText: '#e4e6eb', selected: '#263951', selectedText: '#2d88ff', hover: '#3a3b3c',
    accents: { red: '#f3425f', orange: '#f7923b', yellow: '#f7b928', green: '#45bd62', cyan: '#2abba7', blue: '#4599ff', purple: '#b38bff', pink: '#ff6fa3', comment: '#8a8d91' }
  },
  {
    group: 'x', key: 'default', name: 'X Default', dark: false, font: fonts.x, radius: 16, buttonRadius: 999, menuRadius: 999,
    surface: '#ffffff', layout: '#ffffff', elevated: '#ffffff', text: '#0f1419', muted: '#536471', border: '#cfd9de', divider: '#eff3f4',
    primary: '#1d9bf0', link: '#1d9bf0', success: '#00ba7c', warning: '#ffd400', error: '#f4212e', info: '#1d9bf0',
    header: '#ffffff', headerText: '#0f1419', headerMuted: '#536471', headerBorder: '#eff3f4',
    sider: '#ffffff', siderText: '#0f1419', selected: '#0f14191a', selectedText: '#0f1419', hover: '#0f14190f',
    accents: { ...xAccents, comment: '#536471' }
  },
  {
    group: 'x', key: 'dim', name: 'X Dim', dark: true, font: fonts.x, radius: 16, buttonRadius: 999, menuRadius: 999,
    surface: '#15202b', layout: '#15202b', elevated: '#1e2732', text: '#f7f9f9', muted: '#8b98a5', border: '#38444d', divider: '#38444d',
    primary: '#1d9bf0', link: '#1d9bf0', success: '#00ba7c', warning: '#ffd400', error: '#f4212e', info: '#1d9bf0',
    header: '#15202b', headerText: '#f7f9f9', headerMuted: '#8b98a5', headerBorder: '#38444d',
    sider: '#15202b', siderText: '#f7f9f9', selected: '#f7f9f91a', selectedText: '#f7f9f9', hover: '#f7f9f90f',
    accents: { ...xAccents, comment: '#8b98a5' }
  },
  {
    group: 'x', key: 'lights-out', name: 'X Lights out', dark: true, font: fonts.x, radius: 16, buttonRadius: 999, menuRadius: 999,
    surface: '#000000', layout: '#000000', elevated: '#16181c', text: '#e7e9ea', muted: '#71767b', border: '#2f3336', divider: '#2f3336',
    primary: '#1d9bf0', link: '#1d9bf0', success: '#00ba7c', warning: '#ffd400', error: '#f4212e', info: '#1d9bf0',
    header: '#000000', headerText: '#e7e9ea', headerMuted: '#71767b', headerBorder: '#2f3336',
    sider: '#000000', siderText: '#e7e9ea', selected: '#e7e9ea1a', selectedText: '#e7e9ea', hover: '#e7e9ea0f',
    accents: { ...xAccents, comment: '#71767b' }
  },
  {
    group: 'linkedin', key: 'light', name: 'LinkedIn Light', dark: false, font: fonts.system, radius: 8, buttonRadius: 999,
    surface: '#ffffff', layout: '#f4f2ee', elevated: '#ffffff', text: '#000000e6', muted: '#00000099', border: '#8c8c8c', divider: '#e8e8e8',
    primary: '#0a66c2', link: '#0a66c2', success: '#057642', warning: '#915907', error: '#cc1016', info: '#0a66c2',
    header: '#ffffff', headerText: '#000000e6', headerMuted: '#00000099', headerBorder: '#e8e8e8',
    sider: '#ffffff', siderText: '#000000bf', selected: '#0a66c21a', selectedText: '#0a66c2', hover: '#0000000d',
    accents: { red: '#cc1016', orange: '#b24020', yellow: '#915907', green: '#057642', cyan: '#007e8a', blue: '#0a66c2', purple: '#8344cc', pink: '#b2196e', comment: '#00000099' }
  },
  {
    group: 'linkedin', key: 'dark', name: 'LinkedIn Dark', dark: true, font: fonts.system, radius: 8, buttonRadius: 999,
    surface: '#1b1f23', layout: '#000000', elevated: '#293138', text: '#ffffffe6', muted: '#ffffff99', border: '#8c8c8c', divider: '#38434f',
    primary: '#71b7fb', onPrimary: '#000000', link: '#71b7fb', success: '#7fc15e', warning: '#e7a33e', error: '#f5987e', info: '#71b7fb',
    header: '#1b1f23', headerText: '#ffffffe6', headerMuted: '#ffffff99', headerBorder: '#38434f',
    sider: '#1b1f23', siderText: '#ffffffbf', selected: '#71b7fb26', selectedText: '#71b7fb', hover: '#ffffff14',
    accents: { red: '#f5987e', orange: '#ec9b6b', yellow: '#e7a33e', green: '#7fc15e', cyan: '#44bfd1', blue: '#71b7fb', purple: '#c79ef8', pink: '#f590c4', comment: '#ffffff80' }
  }
]

export const syntaxAccents = {
  comment: 'comment', ip: 'blue', mask: 'orange', port: 'pink', domain: 'green', subdomain: 'cyan', wildcard: 'yellow',
  keyword: 'purple', regex: 'yellow', number: 'orange', option: 'comment', punctuation: 'comment', muted: 'comment',
  error: 'red', directive: 'blue', logic: 'purple', target: 'cyan', key: 'blue', string: 'green', secret: 'red',
  tag: 'purple', pem: 'cyan', base64: 'comment'
}

export function readable(value, background, text, minimum) {
  const color = blend(value, background)
  const base = parseColor(background)
  const ink = blend(text, background)
  if (!color || !base || !ink) return null
  let result = color
  for (let step = 1; step <= 10 && contrast(result, base) < minimum; step++) {
    const amount = step / 10
    const mix = (name) => color[name] * (1 - amount) + ink[name] * amount
    result = { r: mix('r'), g: mix('g'), b: mix('b'), a: 1 }
  }
  return formatColor(result)
}

export function designTheme(palette) {
  const surface = formatColor(blend(palette.surface, null))
  const solid = (value, base = surface) => (value ? formatColor(blend(value, base)) : null)
  const text = solid(palette.text)
  const header = solid(palette.header, palette.layout)
  const primary = solid(palette.primary)
  const flat = solid(palette.sider, palette.layout)
  const raised = palette.dark ? raiseSider({
    sider: flat, layout: solid(palette.layout), text, primary, border: palette.divider || palette.border, itemText: palette.siderText,
    selectedText: palette.selectedText, selected: palette.selected, hover: palette.hover
  }) : null
  const sider = raised ? raised.sider : flat
  const token = {
    colorPrimary: primary,
    colorInfo: solid(palette.info) || primary,
    colorSuccess: solid(palette.success),
    colorWarning: solid(palette.warning),
    colorError: solid(palette.error),
    colorLink: solid(palette.link) || primary,
    colorBgBase: surface,
    colorTextBase: text,
    colorBgContainer: surface,
    colorBgLayout: solid(palette.layout),
    colorBgElevated: solid(palette.elevated),
    colorBorder: solid(palette.border),
    colorBorderSecondary: solid(palette.divider || palette.border),
    colorTextSecondary: solid(palette.muted),
    colorTextDescription: solid(palette.muted),
    borderRadius: palette.radius
  }
  if (palette.font) token.fontFamily = palette.font
  if (contrast(parseColor('#ffffff'), parseColor(primary)) < 3) token.colorTextLightSolid = solid(palette.onPrimary) || surface
  const control = palette.buttonRadius ? { borderRadius: palette.buttonRadius, borderRadiusLG: palette.buttonRadius, borderRadiusSM: palette.buttonRadius } : {}
  const menu = raised ? raised.menu : {
    colorItemBg: sider,
    colorSubItemBg: sider,
    colorItemText: solid(palette.siderText, sider) || text,
    colorItemTextHover: solid(palette.siderText, sider) || text,
    colorItemTextSelected: solid(palette.selectedText, sider) || primary,
    colorItemBgSelected: solid(palette.selected, sider),
    colorItemBgHover: solid(palette.hover, sider)
  }
  if (palette.menuRadius) menu.radiusItem = Math.min(palette.menuRadius, 20)
  const syntax = {}
  for (const [name, accent] of Object.entries(syntaxAccents)) {
    const value = palette.accents && palette.accents[accent]
    if (value) syntax[name] = readable(value, surface, text, name === 'comment' || accent === 'comment' ? 2.4 : 3)
  }
  return {
    id: `${palette.group}:${palette.key}`,
    name: palette.name,
    group: palette.group,
    dark: !!palette.dark,
    token,
    components: { Button: control, Menu: menu, Layout: { colorBgHeader: header, colorBgBody: token.colorBgLayout, colorBgTrigger: header } },
    chrome: {
      header,
      headerText: solid(palette.headerText, header),
      headerStrong: solid(palette.headerText, header),
      headerMuted: solid(palette.headerMuted || palette.headerText, header),
      headerBorder: palette.headerBorder ? solid(palette.headerBorder, header) : 'transparent',
      sider,
      siderBorder: raised ? raised.border : 'transparent',
      siderAccent: raised ? raised.accent : 'transparent',
      siderTrigger: raised ? sider : header,
      siderTriggerText: raised ? menu.colorItemText : solid(palette.headerText, header)
    },
    syntax
  }
}

export function designThemes() {
  return designPalettes.map(designTheme)
}
