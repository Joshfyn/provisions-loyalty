interface Props {
  online: boolean
  pending: number
}

/** Header shows whether the till is online and how many sales are waiting to sync. */
export default function Header({ online, pending }: Props) {
  return (
    <header className="header">
      <div className="brand">Provisions Till</div>
      <div className="status">
        <span className={`dot ${online ? 'on' : 'off'}`} aria-hidden />
        {online ? 'Online' : 'Offline, still selling'}
        <span className="waiting">{pending === 1 ? '1 sale waiting' : `${pending} sales waiting`}</span>
      </div>
    </header>
  )
}
