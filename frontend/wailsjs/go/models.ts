export namespace main {
	
	export class Entry {
	    start: string;
	    end: string;
	    breakMinutes?: number;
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
	        this.breakMinutes = source["breakMinutes"];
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
	    breakMinutes?: number;
	    creditMinutes?: number;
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
	        this.breakMinutes = source["breakMinutes"];
	        this.creditMinutes = source["creditMinutes"];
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
	export class TemplateMap {
	    company: string;
	    name: string;
	    persNr: string;
	    month: string;
	    firstRow: number;
	    day: string;
	    start: string;
	    end: string;
	    duration: string;
	    code: string;
	    remark: string;
	    sum: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new TemplateMap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.company = source["company"];
	        this.name = source["name"];
	        this.persNr = source["persNr"];
	        this.month = source["month"];
	        this.firstRow = source["firstRow"];
	        this.day = source["day"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.duration = source["duration"];
	        this.code = source["code"];
	        this.remark = source["remark"];
	        this.sum = source["sum"];
	        this.note = source["note"];
	    }
	}
	export class TemplateChoice {
	    path: string;
	    map: TemplateMap;
	
	    static createFrom(source: any = {}) {
	        return new TemplateChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.map = this.convertValues(source["map"], TemplateMap);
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
	export class WriteOptions {
	    outputDir: string;
	    logo: string;
	    templatePath: string;
	    templateMap?: TemplateMap;
	
	    static createFrom(source: any = {}) {
	        return new WriteOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputDir = source["outputDir"];
	        this.logo = source["logo"];
	        this.templatePath = source["templatePath"];
	        this.templateMap = this.convertValues(source["templateMap"], TemplateMap);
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

