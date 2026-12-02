import {
  Alert, Badge, Button, Card, Checkbox, Col, Collapse, ConfigProvider, Divider, Dropdown, Form, Input,
  InputNumber, Layout, List, Menu, Modal, Popconfirm, Popover, Radio, Result, Row, Select, Skeleton,
  Space, Statistic, Switch, Table, Tabs, Tag, Tooltip, Upload
} from 'ant-design-vue'

// NOTE: Only the components that the templates use are registered, so the bundle leaves the rest of
// Ant Design out. A new <a-...> tag needs its component here; antd.test.js checks that.
export const components = [
  Alert, Badge, Button, Card, Checkbox, Col, Collapse, ConfigProvider, Divider, Dropdown, Form, Input,
  InputNumber, Layout, List, Menu, Modal, Popconfirm, Popover, Radio, Result, Row, Select, Skeleton,
  Space, Statistic, Switch, Table, Tabs, Tag, Tooltip, Upload
]
