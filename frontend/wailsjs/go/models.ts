export namespace main {
	
	export class Entry {
	    start: string;
	    end: string;
	    code: string;
	    note: string;
	    changedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.start = source["start"];
	        this.end = source["end"];
	        this.code = source["code"];
	        this.note = source["note"];
	        this.changedAt = source["changedAt"];
	    }
	}
	export class LogEntry {
	    at: string;
	    before?: Entry;
	    after?: Entry;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.before = this.convertValues(source["before"], Entry);
	        this.after = this.convertValues(source["after"], Entry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SheetDay {
	    day: number;
	    start?: number;
	    end?: number;
	    code: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new SheetDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.code = source["code"];
	        this.note = source["note"];
	    }
	}
	export class SheetRequest {
	    company: string;
	    name: string;
	    persNr: string;
	    year: number;
	    month: number;
	    days: SheetDay[];
	
	    static createFrom(source: any = {}) {
	        return new SheetRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.company = source["company"];
	        this.name = source["name"];
	        this.persNr = source["persNr"];
	        this.year = source["year"];
	        this.month = source["month"];
	        this.days = this.convertValues(source["days"], SheetDay);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UpdateInfo {
	    current: string;
	    latest: string;
	    available: boolean;
	    url: string;
	    canInstall: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.available = source["available"];
	        this.url = source["url"];
	        this.canInstall = source["canInstall"];
	    }
	}
	export class WriteResult {
	    folder: string;
	    written: string[];
	    existing: string[];
	
	    static createFrom(source: any = {}) {
	        return new WriteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folder = source["folder"];
	        this.written = source["written"];
	        this.existing = source["existing"];
	    }
	}

}

