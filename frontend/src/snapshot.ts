export class Latest {
  private issued = 0;
  private applied = -1;

  begin(): number {
    return ++this.issued;
  }

  isCurrent(ticket: number): boolean {
    return ticket === this.issued;
  }

  adopt(seq: number) {
    this.applied = seq;
  }

  accept(ticket: number, seq = this.applied): boolean {
    if (!this.isCurrent(ticket) || seq < this.applied) return false;
    this.applied = seq;
    return true;
  }
}
