import { Component, type ReactNode } from 'react'
import { Notice } from './Notice'

type Props = { children: ReactNode }
type State = { hasError: boolean }

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false }

  static getDerivedStateFromError(): State {
    return { hasError: true }
  }

  render() {
    if (this.state.hasError) {
      return <Notice
        title="Ошибка интерфейса"
        message="Произошла непредвиденная ошибка. Перезагрузите страницу и попробуйте снова."
        action={{ label: 'Обновить', run: () => window.location.reload() }}
      />
    }
    return this.props.children
  }
}
